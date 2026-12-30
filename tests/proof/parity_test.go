// Package proof holds the repository's zero-diff gate: every case under
// tests/cases of a chart that wraps an upstream chart must render the same
// objects through the wrapper as through the upstream chart alone.
package proof

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/truvity/cd/parity"
)

// upstreamKey maps a wrapper chart to the key its upstream chart's values live
// under. A chart with no upstream (cd-delivery, cd-pipeline) has nothing to be
// at parity with: its goldens and negative fixtures are its whole proof.
var upstreamKey = map[string]string{
	"cd-argocd":   "argo-cd",
	"cd-kargo":    "kargo",
	"cd-rollouts": "argo-rollouts",
}

func TestWrapperRendersTheUpstreamObjects(t *testing.T) {
	helm := parity.RequireHelm(t)

	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}

	cases, err := filepath.Glob(filepath.Join(root, "tests", "cases", "*", "*", "values.yaml"))
	if err != nil {
		t.Fatal(err)
	}

	n := 0

	for _, values := range cases {
		caseDir := filepath.Dir(values)
		chart := filepath.Base(filepath.Dir(caseDir))

		key, ok := upstreamKey[chart]
		if !ok {
			continue
		}

		n++

		t.Run(chart+"/"+filepath.Base(caseDir), func(t *testing.T) {
			archives, err := filepath.Glob(filepath.Join(root, "charts", chart, "charts", key+"-*.tgz"))
			if err != nil || len(archives) == 0 {
				t.Fatalf("no vendored %s archive for %s", key, chart)
			}

			// The one default a wrapper may ship (cd-argocd's image tag) is
			// given to the upstream too, first, so presets and the case's own
			// values win over it as they do in the chart. It is taken from
			// appVersion, so a values.yaml that sets another tag, or any
			// other default, is a difference.
			layers := append(imagePin(t, root, chart, key), presets(t, root, chart, caseDir)...)

			parity.Wrapper{
				Chart:        filepath.Join(root, "charts", chart),
				Upstream:     archives[0],
				Key:          key,
				Release:      chart,
				Namespace:    namespace(caseDir),
				Layers:       append(layers, values),
				OwnTemplates: chart + "/templates/",
			}.AssertZeroDiff(t, helm)
		})
	}

	if n == 0 {
		t.Fatal("no wrapper cases found")
	}
}

// imagePinned names the wrapper charts whose values.yaml sets the upstream's
// image tag over the vendored default (hack/check-app-version.sh).
var imagePinned = map[string]bool{"cd-argocd": true}

// imagePin is the values layer that gives the upstream chart alone the image
// tag the wrapper ships: its appVersion. None for a chart that pins no image.
func imagePin(t *testing.T, root, chart, key string) []string {
	t.Helper()

	if !imagePinned[chart] {
		return nil
	}

	raw, err := os.ReadFile(filepath.Join(root, "charts", chart, "Chart.yaml")) //nolint:gosec // repository path
	if err != nil {
		t.Fatal(err)
	}

	var meta struct {
		AppVersion string `yaml:"appVersion"`
	}
	if err := yaml.Unmarshal(raw, &meta); err != nil {
		t.Fatal(err)
	}

	layer, err := yaml.Marshal(map[string]any{key: map[string]any{"global": map[string]any{
		"image": map[string]any{"tag": meta.AppVersion},
	}}})
	if err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(t.TempDir(), "image-pin.yaml")
	if err := os.WriteFile(path, layer, 0o600); err != nil {
		t.Fatal(err)
	}

	return []string{path}
}

// presets are the values files a case names (tests/cases/<chart>/<case>/presets,
// one per line), layered before the case's own values the way an adopter does.
func presets(t *testing.T, root, chart, caseDir string) []string {
	t.Helper()

	raw, err := os.ReadFile(filepath.Join(caseDir, "presets")) //nolint:gosec // fixture path
	if os.IsNotExist(err) {
		return nil
	}

	if err != nil {
		t.Fatal(err)
	}

	var out []string

	for _, name := range strings.Fields(string(raw)) {
		out = append(out, filepath.Join(root, "charts", chart, "presets", name+".yaml"))
	}

	return out
}

func namespace(caseDir string) string {
	raw, err := os.ReadFile(filepath.Join(caseDir, "namespace")) //nolint:gosec // fixture path
	if err != nil || strings.TrimSpace(string(raw)) == "" {
		return "default"
	}

	return strings.TrimSpace(string(raw))
}
