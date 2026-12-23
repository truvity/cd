package proof

import (
	"fmt"
	"maps"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/truvity/cd/parity"
	"go.yaml.in/yaml/v3"
)

const chartCompanionsCase = "../cases/cd-project/chart-companions/values.yaml"

// withoutChartCompanions is a project's values less its companions of kind
// chart, their pins and their payloads. The platform's four keys, and so
// platformDigest, are untouched.
func withoutChartCompanions(values map[string]any) map[string]any {
	project := parity.Map(values["project"])
	companions := parity.Map(project["companions"])
	for _, name := range slices.Collect(maps.Keys(companions)) {
		if parity.Map(companions[name])["kind"] != "chart" {
			continue
		}
		delete(companions, name)
		for _, key := range []string{"pins", "values"} {
			of := parity.Map(values[key])
			maps.DeleteFunc(of, func(k string, _ any) bool { return strings.HasSuffix(k, "-"+name) })
		}
		for _, entry := range parity.List(project["customers"]) {
			delete(parity.Map(parity.Map(entry)["companions"]), name)
		}
	}
	return values
}

// renderAsIs renders cd-project with values as they are, and returns a refusal
// rather than failing on it.
func renderAsIs(t *testing.T, helm string, values map[string]any) (string, error) {
	t.Helper()
	raw, err := yaml.Marshal(values)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), helm, "template", "project", "../../charts/cd-project", "-f", "-")
	cmd.Stdin = strings.NewReader(string(raw))
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// renderSealed renders cd-project with values, sealing platformDigest with
// the digest the render itself asks for: the platform changing its own keys.
func renderSealed(t *testing.T, helm string, values map[string]any) (string, error) {
	t.Helper()
	digest := regexp.MustCompile(`received sha256 ([0-9a-f]{64})`)
	out, err := renderAsIs(t, helm, values)
	if match := digest.FindStringSubmatch(out); err != nil && match != nil {
		values["platformDigest"] = match[1]
		return renderAsIs(t, helm, values)
	}
	return out, err
}

func platformProject(values map[string]any) map[string]any {
	return parity.Map(parity.Map(values["pipeline"])["project"])
}

// TestProjectChartCompanions: three companions of kind chart within a limit
// of three, each one Application on each install that has a pin, in the
// install's namespace and AppProject; every other Application is the one of
// the project without them.
func TestProjectChartCompanions(t *testing.T) {
	helm := parity.RequireHelm(t)
	render := func(values map[string]any) map[string]string {
		apps := map[string]string{}
		for key, doc := range documents(t, parity.Template(t, helm, "project", "../../charts/cd-project", values)) {
			if strings.HasPrefix(key, "Application ") {
				apps[key] = doc
			}
		}
		return apps
	}
	got := render(companyValues(t, chartCompanionsCase))
	without := render(withoutChartCompanions(companyValues(t, chartCompanionsCase)))
	for key, doc := range without {
		if got[key] != doc {
			t.Errorf("%s moved with the chart companions", key)
		}
	}

	added := map[string]string{}
	for key, doc := range got {
		if _, ok := without[key]; ok {
			continue
		}
		var app struct {
			Metadata struct{ Name string }
			Spec     struct {
				Project     string
				Destination struct{ Namespace string }
				Sources     []struct {
					RepoURL        string `yaml:"repoURL"`
					TargetRevision string `yaml:"targetRevision"`
				}
			}
		}
		if err := yaml.Unmarshal([]byte(doc), &app); err != nil {
			t.Fatal(err)
		}
		s := app.Spec
		added[app.Metadata.Name] = fmt.Sprintf("%s %s %s@%s", s.Project, s.Destination.Namespace, s.Sources[0].RepoURL, s.Sources[0].TargetRevision)
	}
	const charts = "oci://registry.example.com/charts/"
	want := map[string]string{
		"dev-globex-shop-mailer":   "shop-globex-dev shop-globex " + charts + "mailer@0.3.0",
		"dev-globex-shop-reports":  "shop-globex-dev shop-globex " + charts + "reports@v0.2.0",
		"dev-globex-shop-search":   "shop-globex-dev shop-globex " + charts + "search@2.1.0",
		"dev-initech-shop-search":  "shop-initech-dev shop-initech " + charts + "search@2.0.4",
		"stage-globex-shop-search": "shop-globex-stage shop-globex " + charts + "search@2.0.4",
	}
	if !maps.Equal(added, want) {
		t.Errorf("companion Applications:\n got %v\nwant %v", added, want)
	}
}

// TestProjectChartCompanionNamespace: the companion of an install the
// platform gives a namespace runs there too.
func TestProjectChartCompanionNamespace(t *testing.T) {
	helm := parity.RequireHelm(t)
	values := companyValues(t, chartCompanionsCase)
	parity.Map(values["pins"])["stage-initech"] = "1.4.1"
	parity.Map(values["pins"])["stage-initech-mailer"] = "0.3.0"
	out, err := renderSealed(t, helm, values)
	if err != nil {
		t.Fatal(out)
	}
	for _, doc := range documents(t, []byte(out)) {
		if strings.Contains(doc, "name: stage-initech-shop-mailer\n  namespace:") && strings.Contains(doc, "kind: Application") {
			if !strings.Contains(doc, "namespace: billing\n") {
				t.Fatalf("not in the install's namespace:\n%s", doc)
			}
			return
		}
	}
	t.Fatal("no Application stage-initech-shop-mailer")
}

// TestProjectChartCompanionLimit: the limit is the platform's. A limit of 0,
// set or unset, renders a project without chart companions byte for byte as
// before; 3 accepts three, and refuses four.
func TestProjectChartCompanionLimit(t *testing.T) {
	helm := parity.RequireHelm(t)

	t.Run("zero is unset", func(t *testing.T) {
		for _, path := range projectCases(t) {
			if path == chartCompanionsCase {
				continue
			}
			values := companyValues(t, path)
			before := parity.Template(t, helm, "project", "../../charts/cd-project", values)
			pipeline := parity.Map(values["pipeline"])
			if pipeline["project"] == nil {
				pipeline["project"] = map[string]any{}
			}
			platformProject(values)["maxChartCompanions"] = 0
			after, err := renderSealed(t, helm, values)
			if err != nil {
				t.Fatalf("%s: %s", path, after)
			}
			if after != string(before) {
				t.Errorf("%s: a limit of 0 moved the render", path)
			}
		}
	})

	add := func(values map[string]any) {
		parity.Map(parity.Map(values["project"])["companions"])["indexer"] = map[string]any{
			"kind": "chart", "artifact": "oci://registry.example.com/charts/indexer", "semver": ">=0.1.0",
		}
	}
	refused := func(t *testing.T, values map[string]any, message string) {
		t.Helper()
		out, err := renderSealed(t, helm, values)
		if err == nil || !strings.Contains(out, message) {
			t.Fatalf("want the refusal %q, got %v:\n%.600s", message, err, out)
		}
	}

	t.Run("three accepted", func(t *testing.T) {
		if out, err := renderSealed(t, helm, companyValues(t, chartCompanionsCase)); err != nil {
			t.Fatal(out)
		}
	})
	t.Run("four refused", func(t *testing.T) {
		values := companyValues(t, chartCompanionsCase)
		add(values)
		refused(t, values, "declares 4 of kind chart (indexer, mailer, reports, search), and the platform allows 3")
	})
	t.Run("unset refuses one", func(t *testing.T) {
		values := companyValues(t, chartCompanionsCase)
		delete(platformProject(values), "maxChartCompanions")
		refused(t, values, "and the platform allows 0 (pipeline.project.maxChartCompanions, default 0)")
	})
	t.Run("the company cannot raise it", func(t *testing.T) {
		values := companyValues(t, chartCompanionsCase)
		delete(parity.Map(parity.Map(values["project"])["companions"]), "mailer")
		for _, key := range []string{"pins", "values"} {
			maps.DeleteFunc(parity.Map(values[key]), func(k string, _ any) bool { return strings.HasSuffix(k, "-mailer") })
		}
		platformProject(values)["maxChartCompanions"] = 2
		if out, err := renderSealed(t, helm, values); err != nil {
			t.Fatal(out)
		}
		platformProject(values)["maxChartCompanions"] = 3
		// The digest stays the platform's: no re-sealing here.
		out, err := renderAsIs(t, helm, values)
		if err == nil || !strings.Contains(out, "do not match platformDigest") {
			t.Fatalf("want the digest refusal, got %v:\n%.600s", err, out)
		}
	})
}
