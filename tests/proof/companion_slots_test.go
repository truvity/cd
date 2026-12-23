package proof

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/truvity/cd/parity"
	"github.com/truvity/cd/promotiongate"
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

const companionCharts = "oci://registry.example.com/charts/"

// one decodes the rendered object of that kind and name, false if none is.
func one(t *testing.T, docs map[string]string, kind, name string, into any) bool {
	t.Helper()
	for key, doc := range docs {
		if strings.HasPrefix(key, kind+" ") && strings.HasSuffix(key, "/"+name) {
			if err := yaml.Unmarshal([]byte(doc), into); err != nil {
				t.Fatal(err)
			}
			return true
		}
	}
	return false
}

// slotArgs is what a Stage passes to the slots' check.
func slotArgs(t *testing.T, docs map[string]string, stage string) map[string]string {
	t.Helper()
	var live slotStage
	if !one(t, docs, "Stage", stage, &live) {
		t.Fatalf("no Stage %s", stage)
	}
	args := map[string]string{}
	for _, a := range live.Spec.Verification.Args {
		if strings.HasPrefix(a.Name, "companion-") {
			args[a.Name] = a.Value
		}
	}
	return args
}

// withSlots is the companion-checks case with a companion in each slot given,
// and its Application watched.
func withSlots(t *testing.T, slots map[int]string) map[string]any {
	t.Helper()
	values := companyValues(t, "../cases/cd-pipeline/companion-checks/values.yaml")
	project := parity.Map(parity.List(values["projects"])[0])
	companions := parity.Map(project["companions"])
	apps := parity.List(project["applications"])
	for _, n := range slices.Sorted(maps.Keys(slots)) {
		companions[slots[n]] = map[string]any{"repoURL": companionCharts + slots[n], "semver": ">=0.1.0", "slot": n}
		apps = append(apps, fmt.Sprintf("shop-companion-%d", n))
	}
	project["applications"] = apps
	return values
}

// TestPipelineCompanionSlots: with no slot companion nothing is named for
// the slots; with some the Stage names one check and passes it all three
// arguments, each companion in its own slot whatever its name, and the
// AnalysisTemplate declares each with the default "", which is what an unused
// slot resolves to, and names the slot's Application itself.
func TestPipelineCompanionSlots(t *testing.T) {
	helm := parity.RequireHelm(t)
	const stage, check = "dev-globex", "shop-dev-globex-promoted-companions"

	for _, slots := range []map[int]string{nil, {2: "mailer"}, {1: "search", 2: "mailer", 3: "reports"}} {
		t.Run(fmt.Sprintf("%d companions", len(slots)), func(t *testing.T) {
			docs := documents(t, parity.Template(t, helm, "pipeline", "../../charts/cd-pipeline", withSlots(t, slots)))

			var live slotStage
			one(t, docs, "Stage", stage, &live)
			var template slotTemplate
			rendered := one(t, docs, "AnalysisTemplate", check, &template)
			args := slotArgs(t, docs, stage)
			named := slices.ContainsFunc(live.Spec.Verification.AnalysisTemplates, func(a struct{ Name string }) bool { return a.Name == check })

			if len(slots) == 0 {
				if named || rendered || len(args) != 0 {
					t.Fatalf("slots without a slot companion: named %v, args %v", named, args)
				}
				return
			}
			if !named || !rendered {
				t.Fatalf("no %s: %v", check, live.Spec.Verification.AnalysisTemplates)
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
				want, app := "", ""
				if name, ok := slots[i]; ok {
					want = fmt.Sprintf("%[1]s@${{ chartFrom(%[1]q).Version }}", companionCharts+name)
					app = fmt.Sprintf("dev-globex-shop-companion-%d", i)
				}
				if got, ok := args[fmt.Sprintf("companion-%d", i)]; !ok || got != want {
					t.Errorf("companion-%d: got %q (set %v), want %q", i, got, ok, want)
				}
				if got, want := env[fmt.Sprintf("COMPANION_%d", i)], fmt.Sprintf("{{args.companion-%d}}", i); got != want {
					t.Errorf("COMPANION_%d: %q", i, got)
				}
				if got, ok := env[fmt.Sprintf("COMPANION_%d_APP", i)]; !ok || got != app {
					t.Errorf("COMPANION_%d_APP: got %q (set %v), want %q", i, got, ok, app)
				}
			}
		})
	}
}

// TestPipelineCompanionSlotsOfAWholeStage: a Stage given whole names each
// slot's Application itself.
func TestPipelineCompanionSlotsOfAWholeStage(t *testing.T) {
	helm := parity.RequireHelm(t)
	values := map[string]any{
		"promotedVersion": map[string]any{"gateImage": "registry.example.com/promotion-gate@sha256:" + strings.Repeat("0", 64)},
		"git":             map[string]any{"repoURL": "https://git.example.com/acme/gitops.git"},
		"promotion":       map[string]any{"pinFile": "versions/{stage}.yaml", "pinKey": "versions.{stage}"},
		"projects": []any{map[string]any{
			"name":       "docs",
			"chart":      map[string]any{"repoURL": companionCharts + "docs", "semver": ">=1.0.0"},
			"companions": map[string]any{"mailer": map[string]any{"repoURL": companionCharts + "mailer", "semver": ">=0.1.0", "slot": 3}},
			"stages": []any{map[string]any{
				"name": "dev", "applications": []any{"docs-dev", "docs-dev-mail"},
				"companionApplications": map[string]any{"3": "docs-dev-mail"},
				"verification":          map[string]any{"promotedVersion": true},
			}},
		}},
	}
	docs := documents(t, parity.Template(t, helm, "pipeline", "../../charts/cd-pipeline", values))
	env := checkEnv(t, docs, "dev", "docs-dev-promoted-companions", map[string]string{companionCharts + "mailer": "0.3.0"})
	if env["COMPANION_3_APP"] != "docs-dev-mail" || env["COMPANION_3"] != companionCharts+"mailer@0.3.0" || env["COMPANION_1_APP"] != "" {
		t.Errorf("env %v", env)
	}
}

// resolved is a Stage's argument as Kargo passes it: the expression replaced
// by the version of the Freight.
func resolved(t *testing.T, value string, freight map[string]string) string {
	t.Helper()
	return regexp.MustCompile(`\$\{\{ (chartFrom|imageFrom)\("([^"]+)"\)\.(Version|Tag) \}\}`).ReplaceAllStringFunc(value, func(expr string) string {
		repo := strings.Split(expr, `"`)[1]
		version, ok := freight[repo]
		if !ok {
			t.Fatalf("no %s in the Freight", repo)
		}
		return version
	})
}

// withArgs is a check's environment with the Stage's arguments in it. An
// empty argument is one Kargo does not pass: the template's default, "".
func withArgs(t *testing.T, env, args, freight map[string]string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for name, value := range env {
		for arg, v := range args {
			value = strings.ReplaceAll(value, "{{args."+arg+"}}", resolved(t, v, freight))
		}
		out[name] = value
	}
	return out
}

// checkEnv is the environment the slots' check of a Stage runs with, both as
// the chart renders them.
func checkEnv(t *testing.T, docs map[string]string, stage, check string, freight map[string]string) map[string]string {
	t.Helper()
	var template slotTemplate
	if !one(t, docs, "AnalysisTemplate", check, &template) {
		t.Fatalf("no AnalysisTemplate %s", check)
	}
	env := map[string]string{}
	for _, e := range template.Spec.Metrics[0].Provider.Job.Spec.Template.Spec.Containers[0].Env {
		env[e.Name] = e.Value
	}
	return withArgs(t, env, slotArgs(t, docs, stage), freight)
}

// runGate runs the check itself with env, without its wait, against an API
// that holds apps and lets it get the Applications of allowed by name and
// nothing else. It returns the exit code, the report and what was read.
func runGate(t *testing.T, env map[string]string, apps map[string]any, allowed []string) (code int, report string, read []string) {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		namespace := env["ARGOCD_NAMESPACE"]
		if namespace == "" {
			namespace = "argocd"
		}
		name, ok := strings.CutPrefix(r.URL.Path, "/apis/argoproj.io/v1alpha1/namespaces/"+namespace+"/applications/")
		read = append(read, name)
		app, found := apps[name]
		switch {
		case !ok || r.Method != http.MethodGet || !slices.Contains(allowed, name):
			w.WriteHeader(http.StatusForbidden)
		case !found:
			w.WriteHeader(http.StatusNotFound)
		default:
			_ = json.NewEncoder(w).Encode(app)
		}
	}))
	defer srv.Close()
	token := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(token, []byte("token"), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := promotiongate.PromotedCompanionsConfigFromEnv(func(name string) (string, bool) {
		if name == "WAIT_SECONDS" {
			return "0", true
		}
		v, ok := env[name]
		return v, ok
	})
	var out strings.Builder
	if err == nil {
		cfg.Check.APIBase, cfg.Check.TokenFile, cfg.Check.Client = srv.URL, token, srv.Client()
		cfg.Check.Out, cfg.Check.Log = &out, io.Discard
		err = promotiongate.PromotedCompanions(t.Context(), cfg)
	}
	var exit *promotiongate.ExitError
	switch {
	case errors.As(err, &exit):
		return exit.Code, out.String() + err.Error(), read
	case err != nil:
		t.Fatal(err)
	}
	return 0, out.String(), read
}

// live is an Application of one chart, compared at it, Synced and Healthy.
func live(sources ...any) map[string]any {
	return map[string]any{
		"spec": map[string]any{"sources": sources},
		"status": map[string]any{
			"sync":   map[string]any{"status": "Synced", "comparedTo": map[string]any{"sources": sources}},
			"health": map[string]any{"status": "Healthy"},
		},
	}
}

func chartSource(name, version string) map[string]any {
	return map[string]any{"repoURL": companionCharts + name, "targetRevision": version}
}

// TestCompanionSlotsThroughTheGate: what cd-pipeline renders, run by the gate
// itself. The Stage's arguments and the template's environment go in as they
// are, and the Role's names are all it may read.
func TestCompanionSlotsThroughTheGate(t *testing.T) {
	helm := parity.RequireHelm(t)
	docs := documents(t, parity.Template(t, helm, "pipeline", "../../charts/cd-pipeline", withSlots(t, map[int]string{1: "search", 2: "mailer", 3: "reports"})))
	env := checkEnv(t, docs, "dev-globex", "shop-dev-globex-promoted-companions", map[string]string{
		companionCharts + "search": "2.1.0", companionCharts + "mailer": "0.3.0", companionCharts + "reports": "0.2.0",
	})

	var role struct {
		Rules []struct {
			Verbs         []string
			ResourceNames []string `yaml:"resourceNames"`
		}
	}
	if !one(t, docs, "Role", "kargo-verify-cd-acme-shop-dev-globex", &role) || len(role.Rules) != 1 || !slices.Equal(role.Rules[0].Verbs, []string{"get"}) {
		t.Fatalf("Role: %v", role)
	}
	allowed := role.Rules[0].ResourceNames
	apps := func() map[string]any {
		return map[string]any{
			"dev-globex-shop-companion-1": live(chartSource("search", "2.1.0")),
			"dev-globex-shop-companion-2": live(chartSource("mailer", "0.3.0")),
			"dev-globex-shop-companion-3": live(chartSource("reports", "0.2.0")),
		}
	}

	code, report, read := runGate(t, env, apps(), allowed)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, report)
	}
	if want := []string{"dev-globex-shop-companion-1", "dev-globex-shop-companion-2", "dev-globex-shop-companion-3"}; !slices.Equal(read, want) {
		t.Errorf("read %v, want %v", read, want)
	}

	for name, spoil := range map[string]func(map[string]any){
		"wrong version":       func(a map[string]any) { a["dev-globex-shop-companion-2"] = live(chartSource("mailer", "0.2.9")) },
		"wrong repository":    func(a map[string]any) { a["dev-globex-shop-companion-2"] = live(chartSource("search", "0.3.0")) },
		"missing Application": func(a map[string]any) { delete(a, "dev-globex-shop-companion-2") },
	} {
		t.Run(name, func(t *testing.T) {
			spoilt := apps()
			spoil(spoilt)
			if code, report, _ := runGate(t, env, spoilt, allowed); code != promotiongate.ExitFail {
				t.Fatalf("exit %d: %s", code, report)
			}
		})
	}
}

// TestProjectCompanionSlotsThroughTheGate: a company's project under a
// platform that renders the check itself, from the slot numbers alone: the
// arguments the Stage passes and the Applications the chart renders, run by
// the gate. The platform's side never sees a companion's name.
func TestProjectCompanionSlotsThroughTheGate(t *testing.T) {
	helm := parity.RequireHelm(t)
	docs := documents(t, parity.Template(t, helm, "project", "../../charts/cd-project", companyValues(t, chartCompanionsCase)))

	apps := map[string]any{}
	for key, doc := range docs {
		if !strings.HasPrefix(key, "Application ") {
			continue
		}
		var app map[string]any
		if err := yaml.Unmarshal([]byte(doc), &app); err != nil {
			t.Fatal(err)
		}
		apps[parity.Map(app["metadata"])["name"].(string)] = live(parity.List(parity.Map(app["spec"])["sources"])...)
	}

	platform := map[string]string{"WAIT_SECONDS": "600", "POLL_SECONDS": "10", "ARGOCD_NAMESPACE": "cd-acme-shop"}
	var allowed []string
	for n := 1; n <= 3; n++ {
		app := fmt.Sprintf("dev-globex-shop-companion-%d", n)
		allowed = append(allowed, app)
		platform[fmt.Sprintf("COMPANION_%d", n)] = fmt.Sprintf("{{args.companion-%d}}", n)
		platform[fmt.Sprintf("COMPANION_%d_APP", n)] = app
	}
	args := slotArgs(t, docs, "dev-globex")

	pinned := map[string]string{companionCharts + "search": "2.1.0", companionCharts + "mailer": "0.3.0", strings.TrimPrefix(companionCharts, "oci://") + "reports": "v0.2.0"}
	if code, report, _ := runGate(t, withArgs(t, platform, args, pinned), apps, allowed); code != 0 {
		t.Fatalf("exit %d: %s", code, report)
	}

	// Freight the Applications do not render yet.
	promoted := maps.Clone(pinned)
	promoted[companionCharts+"mailer"] = "0.4.0"
	if code, report, _ := runGate(t, withArgs(t, platform, args, promoted), apps, allowed); code != promotiongate.ExitFail {
		t.Fatalf("exit %d: %s", code, report)
	}

	// A platform that gives two slots refuses the third.
	platform["COMPANION_3_APP"] = ""
	if code, report, read := runGate(t, withArgs(t, platform, args, pinned), apps, allowed); code != promotiongate.ExitUsage || len(read) != 0 {
		t.Fatalf("exit %d, read %v: %s", code, read, report)
	}
}
