package promotiongate_test

// The end-to-end operation check against a fake API server over real TLS,
// with the cases of hack/e2e-operation.sh (the script's judge) and the loop
// around them: fail at once, wait, report a change once, give up when the
// wait runs out.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/truvity/cd/promotiongate"
)

const (
	e2eApp  = "dev-shop-app-e2e"
	e2eWant = "1.43.0"
	d1      = "sha256:aaaa"
	d2      = "sha256:bbbb"
)

// e2eApplication renders an Application as an OCI chart produces it: the
// revisions are digests, the version is only in the pin and the Job's name.
// hook and tracked are the suite Job's phase as a Sync hook and its health as
// a tracked resource, "-" for none.
func e2eApplication(pin, phase, synced, resolved, hook, tracked string) string {
	resources := ""
	if tracked != "-" {
		resources = fmt.Sprintf(`{"kind":"Job","name":"shop-e2e-1-43-0","health":{"status":%q}}`, tracked)
	}

	hooks := ""
	if hook != "-" {
		hooks = fmt.Sprintf(`{"kind":"Job","name":"shop-e2e-1-43-0","hookType":"Sync","hookPhase":%q}`, hook)
	}

	return fmt.Sprintf(`{"spec":{"sources":[{"repoURL":"oci://x/shop-e2e","targetRevision":%q}]},`+
		`"status":{"sync":{"revisions":[%q]},"resources":[%s],`+
		`"operationState":{"phase":%q,"message":"m","syncResult":{"revisions":[%q],"resources":[%s]}}}}`,
		pin, resolved, resources, phase, synced, hooks)
}

func runE2E(t *testing.T, answers []string, env map[string]string) pvRun {
	t.Helper()

	api := &fakeAPI{apps: map[string][]string{e2eApp: answers}, reads: map[string]int{}}
	srv := publicCA.tlsServer(t, api)

	dir := t.TempDir()

	caFile := filepath.Join(dir, "ca.crt")
	if err := os.WriteFile(caFile, publicCA.pem, 0o600); err != nil {
		t.Fatal(err)
	}

	tokenFile := filepath.Join(dir, "token")
	if err := os.WriteFile(tokenFile, []byte("sa-token\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	base := map[string]string{
		"APP":          e2eApp,
		"EXPECTED":     e2eWant,
		"WAIT_SECONDS": "30",
		"POLL_SECONDS": "10",
		"JQ":           "/opt/jq/jq",
	}
	for k, v := range env {
		base[k] = v
	}

	cfg, err := promotiongate.E2EOperationConfigFromEnv(func(k string) (string, bool) {
		v, ok := base[k]

		return v, ok
	})
	if err != nil {
		t.Fatalf("config: %v", err)
	}

	clock := newFakeClock()

	var out, log syncBuffer

	cfg.APIBase, cfg.TokenFile, cfg.CAFile = srv.URL, tokenFile, caFile
	cfg.Now, cfg.Sleep, cfg.Out, cfg.Log = clock.Now, clock.Sleep, &out, &log

	err = promotiongate.E2EOperation(t.Context(), cfg)

	return pvRun{code: promotiongate.ExitCode(err), err: err, out: out.String(), stderr: log.String(), api: api}
}

func TestE2EOperationPassesOnASucceededHook(t *testing.T) {
	t.Parallel()

	r := runE2E(t, []string{e2eApplication(e2eWant, "Succeeded", d1, d1, "Succeeded", "-")}, nil)
	wantPV(t, r, 0, e2eApp+": operation Succeeded at 1.43.0, hook Jobs: shop-e2e-1-43-0\n")

	for _, a := range r.api.auth {
		if a != "Bearer sa-token" {
			t.Errorf("Authorization = %q, want the token file's content", a)
		}
	}

	if r.api.paths[0] != "/apis/argoproj.io/v1alpha1/namespaces/argocd/applications/"+e2eApp {
		t.Errorf("path = %s", r.api.paths[0])
	}
}

func TestE2EOperationReadsTheNamespaceItIsGiven(t *testing.T) {
	t.Parallel()

	r := runE2E(t, []string{e2eApplication(e2eWant, "Succeeded", d1, d1, "Succeeded", "-")}, map[string]string{"ARGOCD_NAMESPACE": "delivery"})
	wantPV(t, r, 0)

	if r.api.paths[0] != "/apis/argoproj.io/v1alpha1/namespaces/delivery/applications/"+e2eApp {
		t.Errorf("path = %s", r.api.paths[0])
	}
}

// Before the suite is a hook its Job is a tracked resource: Healthy passes.
func TestE2EOperationPassesOnAHealthyTrackedJob(t *testing.T) {
	t.Parallel()

	r := runE2E(t, []string{e2eApplication(e2eWant, "Succeeded", d1, d1, "-", "Healthy")}, nil)
	wantPV(t, r, 0, e2eApp+": operation Succeeded at 1.43.0, tracked Job: shop-e2e-1-43-0\n")
}

// The version prefix of EXPECTED (v1.43.0) is not in the Job's name.
func TestE2EOperationNamesTheJobByTheVersionWithoutItsPrefix(t *testing.T) {
	t.Parallel()

	r := runE2E(t, []string{e2eApplication("v1.43.0", "Succeeded", d1, d1, "Succeeded", "-")}, map[string]string{"EXPECTED": "v1.43.0"})
	wantPV(t, r, 0, "hook Jobs: shop-e2e-1-43-0\n")
}

// Each way the run is not there yet, in the script's order, waiting until it
// is, with one report line per change.
func TestE2EOperationWaitsThroughEachStage(t *testing.T) {
	t.Parallel()

	r := runE2E(t, []string{
		e2eApplication("1.42.1", "Succeeded", d1, d1, "Succeeded", "-"),
		`{"spec":{"sources":[{"targetRevision":"1.43.0"}]},"status":{}}`,
		e2eApplication(e2eWant, "Running", d1, d1, "Running", "-"),
		e2eApplication(e2eWant, "Succeeded", d1, d2, "Succeeded", "-"),
		e2eApplication(e2eWant, "Succeeded", d1, d1, "Running", "-"),
		e2eApplication(e2eWant, "Succeeded", d1, d1, "-", "Progressing"),
		e2eApplication(e2eWant, "Succeeded", d1, d1, "-", "-"),
		e2eApplication(e2eWant, "Succeeded", d1, d1, "Succeeded", "-"),
	}, map[string]string{"WAIT_SECONDS": "100", "POLL_SECONDS": "1"})
	wantPV(t, r, 0,
		"waiting (0s of 100s): "+e2eApp+": the Application pins 1.42.1, want 1.43.0\n",
		"waiting (1s of 100s): "+e2eApp+": the Application has no operation yet\n",
		"waiting (2s of 100s): "+e2eApp+": the last operation is Running\n",
		"waiting (3s of 100s): "+e2eApp+": the last operation synced "+d1+", the Application resolves "+d2+"\n",
		"waiting (4s of 100s): "+e2eApp+": a hook Job is still running: shop-e2e-1-43-0=Running\n",
		"waiting (5s of 100s): "+e2eApp+": the tracked Job is not complete: shop-e2e-1-43-0=Progressing\n",
		"waiting (6s of 100s): "+e2eApp+": the Application has no e2e Job for 1-43-0 yet\n",
		e2eApp+": operation Succeeded at 1.43.0, hook Jobs: shop-e2e-1-43-0\n",
	)
}

// An Application the API does not answer for yet is waited out.
func TestE2EOperationWaitsForTheApplicationToExist(t *testing.T) {
	t.Parallel()

	r := runE2E(t, []string{"!404", "!503", e2eApplication(e2eWant, "Succeeded", d1, d1, "Succeeded", "-")}, nil)
	wantPV(t, r, 0,
		"waiting (0s of 30s): "+e2eApp+": cannot read Application (HTTP 404)\n",
		"waiting (10s of 30s): "+e2eApp+": cannot read Application (HTTP 503)\n",
	)
}

// The same report is written once, not at every poll.
func TestE2EOperationReportsAChangeOnce(t *testing.T) {
	t.Parallel()

	stale := e2eApplication("1.42.1", "Succeeded", d1, d1, "Succeeded", "-")
	r := runE2E(t, []string{stale, stale, stale, e2eApplication(e2eWant, "Succeeded", d1, d1, "Succeeded", "-")}, map[string]string{"POLL_SECONDS": "5"})
	wantPV(t, r, 0)

	if n := strings.Count(r.out, "waiting ("); n != 1 {
		t.Errorf("%d waiting lines, want 1:\n%s", n, r.out)
	}
}

// What cannot come right fails at once, without waiting for the deadline.
func TestE2EOperationFailsAtOnce(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct{ app, want string }{
		"operation failed": {
			e2eApplication(e2eWant, "Failed", d1, d1, "Failed", "-"),
			"FAIL: " + e2eApp + ": the last operation Failed: m\n",
		},
		"operation errored": {
			e2eApplication(e2eWant, "Error", d1, d1, "-", "-"),
			"FAIL: " + e2eApp + ": the last operation Error: m\n",
		},
		"hook Job failed": {
			e2eApplication(e2eWant, "Succeeded", d1, d1, "Failed", "-"),
			"FAIL: " + e2eApp + ": a hook Job did not succeed: shop-e2e-1-43-0=Failed\n",
		},
		"tracked Job degraded": {
			e2eApplication(e2eWant, "Succeeded", d1, d1, "-", "Degraded"),
			"FAIL: " + e2eApp + ": the tracked Job did not succeed: shop-e2e-1-43-0=Degraded\n",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			r := runE2E(t, []string{tc.app}, nil)
			wantPV(t, r, 1, tc.want)

			if len(r.api.paths) != 1 {
				t.Errorf("%d reads, want 1", len(r.api.paths))
			}
		})
	}
}

func TestE2EOperationFailsWhenTheWaitRunsOut(t *testing.T) {
	t.Parallel()

	r := runE2E(t, []string{e2eApplication(e2eWant, "Running", d1, d1, "Running", "-")}, nil)
	wantPV(t, r, 1, "FAIL: after 30s the end-to-end run for 1.43.0 is not done: the last operation is Running\n")

	if n := len(r.api.paths); n != 4 {
		t.Errorf("%d reads, want 4 (at 0, 10, 20 and 30s)", n)
	}
}

// An unset variable is a usage error (the script ran under `set -u`); an
// empty one is a value.
func TestE2EOperationConfigFromEnv(t *testing.T) {
	t.Parallel()

	env := map[string]string{"APP": "a", "EXPECTED": "1.0.0", "WAIT_SECONDS": "5", "POLL_SECONDS": "0.5s"}
	lookup := func(k string) (string, bool) { v, ok := env[k]; return v, ok }

	cfg, err := promotiongate.E2EOperationConfigFromEnv(lookup)
	if err != nil {
		t.Fatal(err)
	}

	if cfg.App != "a" || cfg.Expected != "1.0.0" || cfg.WaitSeconds != 5 || cfg.Poll.Milliseconds() != 500 || cfg.ArgoCDNamespace != "" {
		t.Errorf("config = %+v", cfg)
	}

	for _, drop := range []string{"APP", "EXPECTED", "WAIT_SECONDS", "POLL_SECONDS"} {
		partial := func(k string) (string, bool) {
			if k == drop {
				return "", false
			}

			return lookup(k)
		}

		if _, err := promotiongate.E2EOperationConfigFromEnv(partial); promotiongate.ExitCode(err) != promotiongate.ExitUsage {
			t.Errorf("without %s: exit code %d (%v), want %d", drop, promotiongate.ExitCode(err), err, promotiongate.ExitUsage)
		}
	}

	env["WAIT_SECONDS"] = "soon"
	if _, err := promotiongate.E2EOperationConfigFromEnv(lookup); promotiongate.ExitCode(err) != promotiongate.ExitUsage {
		t.Errorf("WAIT_SECONDS=soon: exit code %d (%v), want %d", promotiongate.ExitCode(err), err, promotiongate.ExitUsage)
	}
}
