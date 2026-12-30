package proof

import (
	"strconv"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// TestPipelineWarehouseIsAppliedLast proves the order Argo CD applies a
// project in: every Stage and verification template before any Warehouse, so
// that a new Freight is never promoted by a Stage that does not yet know its
// artifacts.
func TestPipelineWarehouseIsAppliedLast(t *testing.T) {
	values := companyValues(t, "../cases/cd-pipeline/companion-checks/values.yaml")
	first, last := map[string]int{}, map[string]int{}
	for _, docs := range renderPipeline(t, values) {
		for _, doc := range docs {
			var obj struct {
				Kind     string `yaml:"kind"`
				Metadata struct {
					Annotations map[string]string `yaml:"annotations"`
				} `yaml:"metadata"`
			}
			if err := yaml.Unmarshal([]byte(doc), &obj); err != nil {
				t.Fatalf("%v\n%s", err, doc)
			}
			raw, ok := obj.Metadata.Annotations["argocd.argoproj.io/sync-wave"]
			if !ok {
				continue
			}
			wave, err := strconv.Atoi(strings.TrimSpace(raw))
			if err != nil {
				t.Fatalf("%s: sync-wave %q", obj.Kind, raw)
			}
			if w, seen := first[obj.Kind]; !seen || wave < w {
				first[obj.Kind] = wave
			}
			if w, seen := last[obj.Kind]; !seen || wave > w {
				last[obj.Kind] = wave
			}
		}
	}
	for _, kind := range []string{"Project", "Warehouse", "Stage", "AnalysisTemplate"} {
		if _, ok := first[kind]; !ok {
			t.Fatalf("the case renders no %s", kind)
		}
	}
	for _, kind := range []string{"Stage", "AnalysisTemplate"} {
		if last[kind] >= first["Warehouse"] {
			t.Errorf("%s in wave %d is not before the Warehouse in wave %d", kind, last[kind], first["Warehouse"])
		}
		if first[kind] <= last["Project"] {
			t.Errorf("%s in wave %d is not after the Project in wave %d", kind, first[kind], last["Project"])
		}
	}
}
