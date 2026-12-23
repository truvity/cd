package proof

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/truvity/cd/parity"
	"go.yaml.in/yaml/v3"
)

type slotStage struct {
	Spec struct {
		Verification struct {
			AnalysisTemplates []struct{ Name string } `yaml:"analysisTemplates"`
			Args              []struct{ Name, Value string }
		}
	}
}

type slotTemplate struct {
	Spec struct {
		Args []struct {
			Name  string
			Value *string
		}
		Metrics []struct {
			Provider struct {
				Job struct {
					Spec struct {
						Template struct {
							Spec struct {
								Containers []struct {
									Command []string
									Env     []struct{ Name, Value string }
								}
							}
						}
					}
				}
			}
		}
	}
}

// TestPipelineCompanionSlots: with no slot companion nothing is named for
// the slots; with one or three the Stage names one check and passes it all
// three arguments, and its AnalysisTemplate declares each with the default
// "", which is what an unused slot resolves to.
func TestPipelineCompanionSlots(t *testing.T) {
	helm := parity.RequireHelm(t)
	const charts = "oci://registry.example.com/charts/"
	const stage, check = "dev-globex", "shop-dev-globex-promoted-companions"

	for _, names := range [][]string{nil, {"mailer"}, {"search", "mailer", "reports"}} {
		t.Run(fmt.Sprintf("%d companions", len(names)), func(t *testing.T) {
			values := companyValues(t, "../cases/cd-pipeline/companion-checks/values.yaml")
			companions := parity.Map(parity.Map(parity.List(values["projects"])[0])["companions"])
			for _, name := range names {
				companions[name] = map[string]any{"repoURL": charts + name, "semver": ">=0.1.0", "slot": true}
			}
			docs := documents(t, parity.Template(t, helm, "pipeline", "../../charts/cd-pipeline", values))

			var live slotStage
			var template *slotTemplate
			for key, doc := range docs {
				switch {
				case strings.HasPrefix(key, "Stage ") && strings.HasSuffix(key, "/"+stage):
					if err := yaml.Unmarshal([]byte(doc), &live); err != nil {
						t.Fatal(err)
					}
				case strings.HasPrefix(key, "AnalysisTemplate ") && strings.HasSuffix(key, "/"+check):
					template = &slotTemplate{}
					if err := yaml.Unmarshal([]byte(doc), template); err != nil {
						t.Fatal(err)
					}
				}
			}

			args := map[string]string{}
			for _, a := range live.Spec.Verification.Args {
				if strings.HasPrefix(a.Name, "companion-") {
					args[a.Name] = a.Value
				}
			}
			named := slices.ContainsFunc(live.Spec.Verification.AnalysisTemplates, func(a struct{ Name string }) bool { return a.Name == check })

			if len(names) == 0 {
				if named || template != nil || len(args) != 0 {
					t.Fatalf("slots without a slot companion: named %v, args %v", named, args)
				}
				return
			}
			if !named || template == nil {
				t.Fatalf("no %s: %v", check, live.Spec.Verification.AnalysisTemplates)
			}

			sorted := slices.Sorted(slices.Values(names))
			for i := 1; i <= 3; i++ {
				want := ""
				if i <= len(sorted) {
					repo := charts + sorted[i-1]
					want = fmt.Sprintf("%s@${{ chartFrom(%q).Version }}", repo, repo)
				}
				got, ok := args[fmt.Sprintf("companion-%d", i)]
				if !ok || got != want {
					t.Errorf("companion-%d: got %q (set %v), want %q", i, got, ok, want)
				}
			}

			if len(template.Spec.Args) != 3 {
				t.Fatalf("template args: %v", template.Spec.Args)
			}
			for i, a := range template.Spec.Args {
				if a.Name != fmt.Sprintf("companion-%d", i+1) || a.Value == nil || *a.Value != "" {
					t.Errorf("template arg %d: %s without the default \"\"", i+1, a.Name)
				}
			}

			container := template.Spec.Metrics[0].Provider.Job.Spec.Template.Spec.Containers[0]
			if !slices.Equal(container.Command, []string{"/ko-app/promotion-gate", "promoted-companions"}) {
				t.Errorf("command %v", container.Command)
			}
			env := map[string]string{}
			for _, e := range container.Env {
				env[e.Name] = e.Value
			}
			for i := 1; i <= 3; i++ {
				if got, want := env[fmt.Sprintf("COMPANION_%d", i)], fmt.Sprintf("{{args.companion-%d}}", i); got != want {
					t.Errorf("COMPANION_%d: %q", i, got)
				}
			}
		})
	}
}
