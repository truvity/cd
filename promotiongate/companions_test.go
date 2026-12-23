package promotiongate_test

import (
	"bytes"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/truvity/cd/promotiongate"
)

func companionRepo(i int) string {
	return fmt.Sprintf("oci://registry.example.com/charts/part%d", i)
}

func companionApp(i int) string { return fmt.Sprintf("shop-companion-%d", i) }

// companionApps is three companions' Applications, each live at 1.0.<slot>,
// beside the chart's own.
func companionApps() map[string][]string {
	apps := map[string][]string{"shop": {application(ociRepo, "", want, want, "Synced", "Healthy", "")}}
	for i := 1; i <= promotiongate.CompanionSlots; i++ {
		rev := fmt.Sprintf("1.0.%d", i)
		apps[companionApp(i)] = []string{application(companionRepo(i), "", rev, rev, "Synced", "Healthy", "")}
	}

	return apps
}

func companionEnv(slots ...string) map[string]string {
	env := map[string]string{"WAIT_SECONDS": "0", "POLL_SECONDS": "1"}
	for i := 1; i <= promotiongate.CompanionSlots; i++ {
		env[fmt.Sprintf("COMPANION_%d", i)] = ""
		env[fmt.Sprintf("COMPANION_%d_APP", i)] = companionApp(i)
	}
	for i, slot := range slots {
		env[fmt.Sprintf("COMPANION_%d", i+1)] = slot
	}

	return env
}

func runPromotedCompanions(t *testing.T, env map[string]string) (string, int, *fakeAPI) {
	t.Helper()

	return runPromotedCompanionsOn(t, companionApps(), env)
}

func runPromotedCompanionsOn(t *testing.T, apps map[string][]string, env map[string]string) (string, int, *fakeAPI) {
	t.Helper()

	api := &fakeAPI{apps: apps, reads: map[string]int{}}
	srv := publicCA.tlsServer(t, api)
	dir := t.TempDir()
	caFile, tokenFile := filepath.Join(dir, "ca.crt"), filepath.Join(dir, "token")

	for file, data := range map[string][]byte{
		caFile:    pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw}),
		tokenFile: []byte("token"),
	} {
		if err := os.WriteFile(file, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	cfg, err := promotiongate.PromotedCompanionsConfigFromEnv(func(name string) (string, bool) {
		v, ok := env[name]

		return v, ok
	})

	var out bytes.Buffer
	if err == nil {
		cfg.Check.APIBase, cfg.Check.TokenFile, cfg.Check.CAFile = srv.URL, tokenFile, caFile
		cfg.Check.Out, cfg.Check.Log = &out, &out
		err = promotiongate.PromotedCompanions(t.Context(), cfg)
	}

	code := 0

	var exit *promotiongate.ExitError
	if errors.As(err, &exit) {
		code = exit.Code
	} else if err != nil {
		t.Fatal(err)
	}

	return out.String(), code, api
}

func slot(i int, version string) string { return companionRepo(i) + "@" + version }

func TestPromotedCompanionsNone(t *testing.T) {
	out, code, api := runPromotedCompanions(t, companionEnv())
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	if len(api.paths) != 0 {
		t.Errorf("unused slots read Applications: %v", api.paths)
	}
}

func TestPromotedCompanionsOne(t *testing.T) {
	out, code, _ := runPromotedCompanions(t, companionEnv(slot(1, "1.0.1")))
	if code != 0 || !strings.Contains(out, "slot 2: unused") {
		t.Fatalf("exit %d:\n%s", code, out)
	}
}

func TestPromotedCompanionsThree(t *testing.T) {
	out, code, api := runPromotedCompanions(t, companionEnv(slot(1, "1.0.1"), slot(2, "1.0.2"), slot(3, "1.0.3")))
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}

	// Each slot reads its own Application, by name, and nothing else.
	const applications = "/apis/argoproj.io/v1alpha1/namespaces/argocd/applications/"
	want := []string{applications + companionApp(1), applications + companionApp(2), applications + companionApp(3)}
	if !slices.Equal(api.paths, want) {
		t.Errorf("read %v, want %v", api.paths, want)
	}
}

// A slot is judged on its own Application: another slot's, live at the very
// version, does not make up for it.
func TestPromotedCompanionsJudgesTheSlotsOwnApplication(t *testing.T) {
	out, code, _ := runPromotedCompanions(t, companionEnv(slot(2, "1.0.2")))
	if code != promotiongate.ExitFail || !strings.Contains(out, "renders no source from "+companionRepo(2)) {
		t.Fatalf("exit %d:\n%s", code, out)
	}
}

func TestPromotedCompanionsMissingApplication(t *testing.T) {
	apps := companionApps()
	delete(apps, companionApp(2))

	out, code, _ := runPromotedCompanionsOn(t, apps, companionEnv(slot(1, "1.0.1"), slot(2, "1.0.2")))
	if code != promotiongate.ExitFail || !strings.Contains(out, "HTTP 404") {
		t.Fatalf("exit %d:\n%s", code, out)
	}
}

func TestPromotedCompanionsNotLive(t *testing.T) {
	for name, app := range map[string]string{
		"out of sync":  application(companionRepo(1), "", "1.0.1", "1.0.1", "OutOfSync", "Healthy", ""),
		"degraded":     application(companionRepo(1), "", "1.0.1", "1.0.1", "Synced", "Degraded", ""),
		"not compared": application(companionRepo(1), "", "1.0.1", "1.0.0", "Synced", "Healthy", ""),
		"syncing":      application(companionRepo(1), "", "1.0.1", "1.0.1", "Synced", "Healthy", "Running"),
	} {
		t.Run(name, func(t *testing.T) {
			apps := map[string][]string{companionApp(1): {app}}
			if out, code, _ := runPromotedCompanionsOn(t, apps, companionEnv(slot(1, "1.0.1"))); code != promotiongate.ExitFail {
				t.Fatalf("exit %d:\n%s", code, out)
			}
		})
	}
}

// The platform names each slot's Application. A filled slot it names none
// for, a name that is not one, or an unset variable is refused before
// anything is read.
func TestPromotedCompanionsApplicationIsThePlatforms(t *testing.T) {
	for _, app := range []string{"", " ", "../../pods/x", "shop?watch=true", "shop shop-companion-1", "Shop", "shop-"} {
		env := companionEnv(slot(1, "1.0.1"))
		env["COMPANION_1_APP"] = app

		out, code, api := runPromotedCompanions(t, env)
		if code != promotiongate.ExitUsage || len(api.paths) != 0 {
			t.Errorf("%q: exit %d, read %v:\n%s", app, code, api.paths, out)
		}
	}

	env := companionEnv()
	env["COMPANION_3_APP"] = ""

	if out, code, _ := runPromotedCompanions(t, env); code != 0 {
		t.Errorf("a slot not given and not filled: exit %d:\n%s", code, out)
	}

	delete(env, "COMPANION_3_APP")

	if out, code, _ := runPromotedCompanions(t, env); code != promotiongate.ExitUsage {
		t.Errorf("unset Application: exit %d:\n%s", code, out)
	}
}

func TestPromotedCompanionsWrongVersionInAnySlot(t *testing.T) {
	for wrong := 1; wrong <= promotiongate.CompanionSlots; wrong++ {
		t.Run(fmt.Sprintf("slot %d", wrong), func(t *testing.T) {
			slots := []string{slot(1, "1.0.1"), slot(2, "1.0.2"), slot(3, "1.0.3")}
			slots[wrong-1] = slot(wrong, "9.9.9")

			out, code, _ := runPromotedCompanions(t, companionEnv(slots...))
			if code != promotiongate.ExitFail || !strings.Contains(out, "9.9.9 is not live") {
				t.Fatalf("exit %d:\n%s", code, out)
			}
		})
	}
}

func TestPromotedCompanionsFailsWhenNoneRendersIt(t *testing.T) {
	out, code, _ := runPromotedCompanions(t, companionEnv("oci://registry.example.com/charts/absent@1.0.0"))
	if code != promotiongate.ExitFail {
		t.Fatalf("exit %d:\n%s", code, out)
	}
}

// Only a slot with nothing in it is skipped: a version that did not resolve,
// an argument left unsubstituted, or an unset variable is refused.
func TestPromotedCompanionsRefusesAMalformedSlot(t *testing.T) {
	for _, value := range []string{companionRepo(1) + "@", "@1.0.0", "{{args.companion-1}}", "1.0.0", " "} {
		if out, code, _ := runPromotedCompanions(t, companionEnv(value)); code != promotiongate.ExitUsage {
			t.Errorf("%q: exit %d:\n%s", value, code, out)
		}
	}

	env := companionEnv()
	delete(env, "COMPANION_2")

	if out, code, _ := runPromotedCompanions(t, env); code != promotiongate.ExitUsage {
		t.Errorf("unset slot: exit %d:\n%s", code, out)
	}
}
