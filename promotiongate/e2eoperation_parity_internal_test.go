package promotiongate

// Differential proof of the e2e-operation judge: the jq program of
// verify-e2e-operation.sh, read from the chart's own script so the two cannot
// drift while both exist, run by a real jq over the same Applications, must
// print what the Go port prints and fail where it fails. Skipped where no jq
// is installed.

import (
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestJQParityE2EOperation(t *testing.T) {
	t.Parallel()

	jq := requireJQ(t)

	script, err := os.ReadFile(filepath.Join("..", "charts", "cd-pipeline", "files", "verify-e2e-operation.sh"))
	if err != nil {
		t.Fatal(err)
	}

	m := regexp.MustCompile(`(?s)--arg exp "\$EXPECTED" '(.*?)'\n`).FindSubmatch(script)
	if m == nil {
		t.Fatal("the judge program is not in the script any more")
	}

	program := string(m[1])

	pin := func(rev string) string {
		return `"spec":{"sources":[{"repoURL":"oci://x/shop-e2e","targetRevision":"` + rev + `"}]}`
	}
	job := func(name, phaseKey, phase string, extra string) string {
		return `{"kind":"Job","name":"` + name + `",` + extra + `"` + phaseKey + `":` + phase + `}`
	}
	hook := func(name, phase string) string {
		return `{"kind":"Job","name":"` + name + `","hookType":"Sync","hookPhase":` + phase + `}`
	}
	op := func(phase, synced, hooks string) string {
		return `"operationState":{"phase":"` + phase + `","message":"m","syncResult":{"revisions":[` + synced + `],"resources":[` + hooks + `]}}`
	}
	status := func(resolved, resources, operation string) string {
		return `"status":{"sync":{"revisions":[` + resolved + `]},"resources":[` + resources + `],` + operation + `}`
	}
	app := func(spec, st string) string { return `{` + spec + `,` + st + `}` }

	const (
		d1 = `"sha256:aaaa"`
		d2 = `"sha256:bbbb"`
	)

	named := `shop-e2e-1-43-0`
	healthy := job(named, "health", `{"status":"Healthy"}`, "")
	progress := job(named, "health", `{"status":"Progressing"}`, "")
	degraded := job(named, "health", `{"status":"Degraded"}`, "")
	noHealth := `{"kind":"Job","name":"` + named + `"}`

	apps := []string{
		// Not an Application at all, and what the API can hand back.
		``, `{}`, `null`, `"x"`, `[]`, `not json`,
		`{"spec":"x"}`, `{"spec":{}}`, `{"status":"x","spec":{}}`,
		// The pin: absent, the old version, the version, several sources.
		`{"spec":{"source":null}}`,
		`{"spec":{"source":{"targetRevision":"1.43.0"}}}`,
		`{"spec":{"source":{"targetRevision":"1.42.1"}}}`,
		`{"spec":{"source":{}}}`,
		`{"spec":{"sources":[]}}`,
		`{"spec":{"sources":{}}}`,
		`{"spec":{"sources":{"a":{"targetRevision":"1.43.0"}}}}`,
		`{"spec":{"sources":"x"}}`,
		`{"spec":{"sources":[null,{"targetRevision":"1.43.0"}]}}`,
		`{"spec":{"sources":[false]}}`,
		`{"spec":{"sources":[{"targetRevision":2},{"targetRevision":"1.43.0"}]}}`,
		`{"spec":{"sources":[{"targetRevision":true},{"targetRevision":{"a":1}}]}}`,
		`{"spec":{"sources":["x"]}}`,
		`{"spec":{"sources":[{"targetRevision":"1.42.1"},{"targetRevision":"1.41.0"}]}}`,
		// The operation: none, running, failed, errored, odd shapes.
		app(pin("1.43.0"), `"status":{}`),
		app(pin("1.43.0"), `"status":{"operationState":null}`),
		app(pin("1.43.0"), `"status":{"operationState":"x"}`),
		app(pin("1.43.0"), `"status":{"operationState":{}}`),
		app(pin("1.43.0"), `"status":{"operationState":{"phase":"Running"}}`),
		app(pin("1.43.0"), `"status":{"operationState":{"phase":"Terminating"}}`),
		app(pin("1.43.0"), `"status":{"operationState":{"phase":"Failed","message":"boom"}}`),
		app(pin("1.43.0"), `"status":{"operationState":{"phase":"Failed"}}`),
		app(pin("1.43.0"), `"status":{"operationState":{"phase":"Error","message":false}}`),
		app(pin("1.43.0"), `"status":{"operationState":{"phase":"Failed","message":{"a":1}}}`),
		app(pin("1.43.0"), `"status":{"operationState":{"phase":7}}`),
		app(pin("1.43.0"), `"status":{"operationState":{"phase":"Succeeded","syncResult":"x"}}`),
		app(pin("1.43.0"), `"status":{"sync":"x","operationState":{"phase":"Succeeded"}}`),
		// The revisions the operation synced and the Application resolves.
		app(pin("1.43.0"), status(d1, ``, `"operationState":{"phase":"Succeeded"}`)),
		app(pin("1.43.0"), status(d1, ``, op("Succeeded", d2, ``))),
		app(pin("1.43.0"), status(d2+`,`+d1, ``, op("Succeeded", d1+`,`+d2, ``))),
		app(pin("1.43.0"), status(d1+`,`+d1, ``, op("Succeeded", d1, ``))),
		app(pin("1.43.0"), status(``, ``, op("Succeeded", ``, ``))),
		app(pin("1.43.0"), `"status":{"sync":{"revision":"r","revisions":["q"]},"operationState":{"phase":"Succeeded","syncResult":{"revision":"q","revisions":["r"]}}}`),
		app(pin("1.43.0"), `"status":{"sync":{"revision":"r"},"operationState":{"phase":"Succeeded","syncResult":{"revision":"r"}}}`),
		app(pin("1.43.0"), `"status":{"sync":{"revision":"r","revisions":null},"operationState":{"phase":"Succeeded","syncResult":{"revision":"r","revisions":false}}}`),
		app(pin("1.43.0"), `"status":{"sync":{"revision":"r","revisions":"x"},"operationState":{"phase":"Succeeded","syncResult":{"revision":"r"}}}`),
		app(pin("1.43.0"), `"status":{"sync":{"revision":"r","revisions":{"a":1}},"operationState":{"phase":"Succeeded","syncResult":{"revision":"r"}}}`),
		app(pin("1.43.0"), `"status":{"sync":{"revisions":[1,null,"",true]},"operationState":{"phase":"Succeeded","syncResult":{"revisions":[true,1]}}}`),
		app(pin("1.43.0"), `"status":{"sync":{"revisions":[[1]]},"operationState":{"phase":"Succeeded","syncResult":{"revisions":[[1]]}}}`),
		// The hook Jobs of the operation.
		app(pin("1.43.0"), status(d1, ``, op("Succeeded", d1, hook(named, `"Succeeded"`)))),
		app(pin("1.43.0"), status(d1, ``, op("Succeeded", d1, hook(named, `"Succeeded"`)+`,`+hook("shop-e2e-1-43-0-b", `"Succeeded"`)))),
		app(pin("1.43.0"), status(d1, ``, op("Succeeded", d1, hook("shop-e2e-1-43-0", `"Succeeded"`)+`,`+hook("shop-e2e-1-43-0", `"Running"`)))),
		app(pin("1.43.0"), status(d1, ``, op("Succeeded", d1, hook(named, `"Running"`)))),
		app(pin("1.43.0"), status(d1, ``, op("Succeeded", d1, hook(named, `"Failed"`)))),
		app(pin("1.43.0"), status(d1, ``, op("Succeeded", d1, hook(named, `"Error"`)))),
		app(pin("1.43.0"), status(d1, ``, op("Succeeded", d1, hook(named, `"Failed"`)+`,`+hook(named, `"Running"`)))),
		app(pin("1.43.0"), status(d1, ``, op("Succeeded", d1, hook(named, `null`)))),
		app(pin("1.43.0"), status(d1, ``, op("Succeeded", d1, hook(named, `3`)))),
		app(pin("1.43.0"), status(d1, ``, op("Succeeded", d1, hook("shop-e2e-1-42-1", `"Failed"`)))),
		app(pin("1.43.0"), status(d1, ``, op("Succeeded", d1, hook("shop-e2e", `"Succeeded"`)))),
		app(pin("1.43.0"), status(d1, ``, op("Succeeded", d1, `{"kind":"Job","name":"`+named+`","hookType":"PreSync","hookPhase":"Failed"}`))),
		app(pin("1.43.0"), status(d1, ``, op("Succeeded", d1, `{"kind":"Pod","name":"`+named+`","hookType":"Sync","hookPhase":"Failed"}`))),
		app(pin("1.43.0"), status(d1, ``, op("Succeeded", d1, `{"kind":"Job","name":7,"hookType":"Sync"}`))),
		app(pin("1.43.0"), status(d1, ``, op("Succeeded", d1, `{"kind":"Job","hookType":"Sync"}`))),
		app(pin("1.43.0"), status(d1, ``, op("Succeeded", d1, `{"kind":"Job"}`))),
		app(pin("1.43.0"), status(d1, ``, op("Succeeded", d1, `null`))),
		app(pin("1.43.0"), status(d1, ``, op("Succeeded", d1, `"x"`))),
		app(pin("1.43.0"), `"status":{"sync":{"revisions":["a"]},"operationState":{"phase":"Succeeded","syncResult":{"revisions":["a"],"resources":"x"}}}`),
		app(pin("1.43.0"), `"status":{"sync":{"revisions":["a"]},"operationState":{"phase":"Succeeded","syncResult":{"revisions":["a"],"resources":{"j":`+hook(named, `"Succeeded"`)+`}}}}`),
		// The tracked Job, before the suite is a hook.
		app(pin("1.43.0"), status(d1, healthy, op("Succeeded", d1, ``))),
		app(pin("1.43.0"), status(d1, healthy+`,`+healthy, op("Succeeded", d1, ``))),
		app(pin("1.43.0"), status(d1, healthy+`,`+progress, op("Succeeded", d1, ``))),
		app(pin("1.43.0"), status(d1, healthy+`,`+degraded, op("Succeeded", d1, ``))),
		app(pin("1.43.0"), status(d1, progress, op("Succeeded", d1, ``))),
		app(pin("1.43.0"), status(d1, degraded, op("Succeeded", d1, ``))),
		app(pin("1.43.0"), status(d1, noHealth, op("Succeeded", d1, ``))),
		app(pin("1.43.0"), status(d1, job(named, "health", `{"status":null}`, ""), op("Succeeded", d1, ``))),
		app(pin("1.43.0"), status(d1, job(named, "health", `"x"`, ""), op("Succeeded", d1, ``))),
		app(pin("1.43.0"), status(d1, job("other", "health", `{"status":"Healthy"}`, ""), op("Succeeded", d1, ``))),
		app(pin("1.43.0"), status(d1, `{"kind":"Deployment","name":"`+named+`"}`, op("Succeeded", d1, ``))),
		app(pin("1.43.0"), status(d1, `{"kind":"Job","name":null}`, op("Succeeded", d1, ``))),
		app(pin("1.43.0"), status(d1, `{"kind":"Pod"},{"kind":"Job","name":null}`, op("Succeeded", d1, ``))),
		app(pin("1.43.0"), `"status":{"sync":{"revisions":["a"]},"resources":"x","operationState":{"phase":"Succeeded","syncResult":{"revisions":["a"]}}}`),
		app(pin("1.43.0"), `"status":{"sync":{"revisions":["a"]},"resources":false,"operationState":{"phase":"Succeeded","syncResult":{"revisions":["a"]}}}`),
		// A hook wins over a tracked Job.
		app(pin("1.43.0"), status(d1, degraded, op("Succeeded", d1, hook(named, `"Succeeded"`)))),
		// The single-source form.
		`{"spec":{"source":{"targetRevision":"1.43.0"}},` + status(d1, healthy, op("Succeeded", d1, ``)) + `}`,
		// A stream of Applications: each judged, the last one's exit status.
		app(pin("1.43.0"), status(d1, healthy, op("Succeeded", d1, ``))) + ` ` + app(pin("1.42.1"), `"status":{}`),
		app(pin("1.43.0"), status(d1, healthy, op("Succeeded", d1, ``))) + ` "x"`,
	}

	for _, exp := range []string{"1.43.0", "v1.43.0", "1.42.1", "release-1.43.0-rc.1", "", "latest", "v1.43", "2"} {
		for _, body := range apps {
			wantOut, wantOK := runJQ(t, jq, body, program, "--arg", "exp", exp)
			gotOut, gotOK := jqRaw(body, io.Discard, func(v any) ([]string, error) {
				s, err := judgeE2E(v, exp)
				if err != nil {
					return nil, err
				}

				return []string{s}, nil
			})

			if gotOut != wantOut || gotOK != wantOK {
				t.Errorf("judgeE2E %q over %s:\n jq: %q ok=%v\n go: %q ok=%v", exp, strings.TrimSpace(body), wantOut, wantOK, gotOut, gotOK)
			}
		}
	}
}
