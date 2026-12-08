package promotiongate

// The end-to-end operation check of a Kargo Stage whose promotion ran the
// product's end-to-end suite through the `argocd-update` step on the
// end-to-end Application. The step wrote a sync operation on the Application
// and waited for it; this check asks the Application what that operation did,
// so a Freight is verified only when the suite ran for the version it
// promoted. A line-for-line port of verify-e2e-operation.sh.
//
// It holds until (a) the Application's spec pins the promoted version (its
// targetRevision is Expected, so a stale parent render is waited out), (b)
// the last operation has phase Succeeded, (c) that operation synced the
// revision the spec currently resolves to (syncResult revisions equal
// status.sync revisions; for an OCI chart both are digests, never the version
// string), and (d) the suite's Job for Expected succeeded: either a Sync-hook
// Job of the operation with hookPhase Succeeded, or, while the Job is still a
// tracked resource (no hook), a Job of that version Healthy in the
// Application's resources. The Job is named `<project>-e2e-<version with
// dashes>`. A Failed or Errored operation, or a Job that did not succeed,
// fails at once.
//
// Not checked: that the operation finished after the Promotion started. The
// check does not know the Promotion; (a) and (c) tie the operation to the
// promoted revision instead.

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// E2EOperationConfig is the end-to-end operation check's input;
// [E2EOperationConfigFromEnv] fills it from the environment the script read.
type E2EOperationConfig struct {
	App             string // APP: the end-to-end Application's name
	Expected        string // EXPECTED: the targetRevision, prefix included
	ArgoCDNamespace string // ARGOCD_NAMESPACE, default argocd
	WaitSeconds     int64  // WAIT_SECONDS
	Poll            time.Duration

	// APIBase, TokenFile and CAFile locate the API server and the pod's
	// ServiceAccount credentials; empty is the in-cluster default. The
	// token and the CA are read at every request.
	APIBase   string
	TokenFile string
	CAFile    string
	// Client reads the Application; nil is a client that trusts CAFile
	// alone, with a 20 s limit per request.
	Client *http.Client
	// Now and Sleep are the clock; nil is the wall clock.
	Now   func() time.Time
	Sleep func(ctx context.Context, d time.Duration) error
	// Out receives the report (the script's stdout); Log what went wrong
	// reading (its stderr). nil is os.Stdout and os.Stderr.
	Out io.Writer
	Log io.Writer
}

// E2EOperationConfigFromEnv reads the check's environment. The script ran
// under `set -u`, so an UNSET variable is an error while an empty one is a
// value; lookup is os.LookupEnv's shape. JQ is accepted and ignored. A
// missing or malformed variable is an [ExitError] with [ExitUsage].
func E2EOperationConfigFromEnv(lookup func(string) (string, bool)) (E2EOperationConfig, error) {
	var (
		cfg  E2EOperationConfig
		errs []string
	)

	set := func(name string) string {
		v, ok := lookup(name)
		if !ok {
			errs = append(errs, name+": parameter not set")
		}

		return v
	}

	cfg.App = set("APP")
	cfg.Expected = set("EXPECTED")

	if v, _ := lookup("ARGOCD_NAMESPACE"); v != "" {
		cfg.ArgoCDNamespace = v
	}

	if v := set("WAIT_SECONDS"); v != "" {
		n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		if err != nil {
			errs = append(errs, fmt.Sprintf("WAIT_SECONDS: %q is not an integer", v))
		}

		cfg.WaitSeconds = n
	}

	if v := set("POLL_SECONDS"); v != "" {
		d, err := sleepDuration(v)
		if err != nil {
			errs = append(errs, "POLL_SECONDS: "+err.Error())
		}

		cfg.Poll = d
	}

	if len(errs) > 0 {
		return cfg, exitf(ExitUsage, fmt.Errorf("%s", strings.Join(errs, "; ")))
	}

	return cfg, nil
}

// E2EOperation runs the check to its verdict: nil when the Application's last
// operation ran the suite for the promoted version and it succeeded, an
// [ExitError] when it failed or the wait ran out (the report is already
// written), ctx's error when cancelled.
func E2EOperation(ctx context.Context, cfg E2EOperationConfig) error {
	if cfg.ArgoCDNamespace == "" {
		cfg.ArgoCDNamespace = "argocd"
	}

	if cfg.APIBase == "" {
		cfg.APIBase = DefaultAPIBase
	}

	if cfg.TokenFile == "" {
		cfg.TokenFile = DefaultTokenFile
	}

	if cfg.CAFile == "" {
		cfg.CAFile = DefaultCAFile
	}

	if cfg.Now == nil {
		cfg.Now = time.Now
	}

	if cfg.Sleep == nil {
		cfg.Sleep = sleepContext
	}

	if cfg.Out == nil {
		cfg.Out = os.Stdout
	}

	if cfg.Log == nil {
		cfg.Log = os.Stderr
	}

	started := cfg.Now().Unix()
	last := ""

	for {
		line := judgeE2EApp(ctx, cfg)
		if ctx.Err() != nil {
			return ctx.Err()
		}

		verdict, msg := line, line
		if i := strings.IndexByte(line, ' '); i >= 0 {
			verdict, msg = line[:i], line[i+1:]
		}

		switch verdict {
		case "ok":
			_, _ = fmt.Fprintf(cfg.Out, "%s: %s\n", cfg.App, msg)

			return nil
		case "fail":
			_, _ = fmt.Fprintf(cfg.Out, "FAIL: %s: %s\n", cfg.App, msg)

			return exitf(ExitFail, fmt.Errorf("%s: %s", cfg.App, msg))
		}

		now := cfg.Now().Unix()
		if now-started >= cfg.WaitSeconds {
			_, _ = fmt.Fprintf(cfg.Out, "FAIL: after %ds the end-to-end run for %s is not done: %s\n", cfg.WaitSeconds, cfg.Expected, msg)

			return exitf(ExitFail, fmt.Errorf("after %ds the end-to-end run for %s is not done", cfg.WaitSeconds, cfg.Expected))
		}

		if msg != last {
			_, _ = fmt.Fprintf(cfg.Out, "waiting (%ds of %ds): %s: %s\n", now-started, cfg.WaitSeconds, cfg.App, msg)
			last = msg
		}

		if err := cfg.Sleep(ctx, cfg.Poll); err != nil {
			return err
		}
	}
}

// judgeE2EApp reads the Application and returns "<verdict> <message>"; ""
// when it could not be judged (counted as waiting, like the script's empty
// jq output).
func judgeE2EApp(ctx context.Context, cfg E2EOperationConfig) string {
	u := cfg.APIBase + "/apis/argoproj.io/v1alpha1/namespaces/" + cfg.ArgoCDNamespace + "/applications/" + cfg.App

	token := readFileSub(cfg.TokenFile, cfg.Log)

	client := cfg.Client
	if client == nil {
		c, err := caClient(cfg.CAFile, u, 20*time.Second)
		if err != nil {
			return "wait cannot read Application (HTTP 000)"
		}

		client = c
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, http.NoBody)
	if err != nil {
		return "wait cannot read Application (HTTP 000)"
	}

	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "*/*")

	r := do(client, req)
	if r.status != "200" {
		return "wait cannot read Application (HTTP " + r.status + ")"
	}

	if r.exit != 0 {
		// A body cut short: curl appended its complaint to it and jq could
		// not parse the result.
		_, _ = fmt.Fprintf(cfg.Log, "jq: error (at <stdin>:0): Cannot parse input: %v\n", r.err)

		return ""
	}

	out, _ := jqRaw(r.body, cfg.Log, func(v any) ([]string, error) {
		s, err := judgeE2E(v, cfg.Expected)
		if err != nil {
			return nil, err
		}

		return []string{s}, nil
	})

	return substitution(out)
}

var leadingNonDigits = regexp.MustCompile(`^[^0-9]*`)

// dashed is `$exp | sub("^[^0-9]*"; "") | gsub("\\."; "-")`: the version the
// Job's name carries.
func dashed(exp string) string {
	return strings.ReplaceAll(leadingNonDigits.ReplaceAllString(exp, ""), ".", "-")
}

// revisions is the script's `def revs: ([.revision] + (.revisions // [])) |
// map(select(. != null and . != ""))`.
func revisions(obj any) ([]any, error) {
	rev, err := field(obj, "revision")
	if err != nil {
		return nil, err
	}

	more, err := orDefault(obj, nil, "revisions")
	if err != nil {
		return nil, err
	}

	all := []any{rev}

	switch t := more.(type) {
	case nil:
	case []any:
		all = append(all, t...)
	default:
		return nil, jqErrorf("array (%s) and %s cannot be added", toJSON(all), jqDescribe(more))
	}

	var out []any

	for _, v := range all {
		if v != nil && v != "" {
			out = append(out, v)
		}
	}

	return out, nil
}

// sameRevisions is `($a | sort) == ($b | sort)`: the two lists hold the same
// values, whatever their order.
func sameRevisions(a, b []any) bool {
	if len(a) != len(b) {
		return false
	}

	count := map[string]int{}
	for _, v := range a {
		count[toJSON(v)]++
	}

	for _, v := range b {
		count[toJSON(v)]--
	}

	for _, n := range count {
		if n != 0 {
			return false
		}
	}

	return true
}

// e2eJobs is `[(<list> // [])[] | select(<kind test> and (.name |
// endswith("-e2e-" + $dashed)))]`: the Jobs of the suite for this version
// among the resources, where match says whether a resource is of the kind
// wanted. This is the one place a Job is told to be the suite's.
func e2eJobs(list any, dashedVersion string, match func(res any) (bool, error)) ([]any, error) {
	if !truthy(list) {
		list = []any{}
	}

	items, err := iterate(list)
	if err != nil {
		return nil, err
	}

	var out []any

	for _, it := range items {
		ok, err := match(it)
		if err != nil {
			return nil, err
		}

		if !ok {
			continue
		}

		name, err := field(it, "name")
		if err != nil {
			return nil, err
		}

		s, isString := name.(string)
		if !isString {
			return nil, jqErrorf("%s cannot be matched, as it is not a string", jqDescribe(name))
		}

		if strings.HasSuffix(s, "-e2e-"+dashedVersion) {
			out = append(out, it)
		}
	}

	return out, nil
}

// fieldIs is `.k == want` for a string want.
func fieldIs(obj any, k, want string) (bool, error) {
	v, err := field(obj, k)

	return v == want, err
}

// namesAndPhases is `map("\(.name)=\(.<key> // "unknown")") | join(", ")`.
func namesAndPhases(jobs []any, key ...string) (string, error) {
	parts := make([]string, 0, len(jobs))

	for _, j := range jobs {
		name, err := field(j, "name")
		if err != nil {
			return "", err
		}

		phase, err := orDefault(j, "unknown", key...)
		if err != nil {
			return "", err
		}

		parts = append(parts, interp(name)+"="+interp(phase))
	}

	return strings.Join(parts, ", "), nil
}

// jobNames is `map(.name) | join(", ")`.
func jobNames(jobs []any) (string, error) {
	parts := make([]string, 0, len(jobs))

	for _, j := range jobs {
		name, err := field(j, "name")
		if err != nil {
			return "", err
		}

		parts = append(parts, interp(name))
	}

	return strings.Join(parts, ", "), nil
}

// allPhase is `all(<path> == want)` over jobs.
func allPhase(jobs []any, want string, key ...string) (bool, error) {
	for _, j := range jobs {
		v, err := path(j, key...)
		if err != nil {
			return false, err
		}

		if v != want {
			return false, nil
		}
	}

	return true, nil
}

// anyPhase is `any(<path> == a or <path> == b)` over jobs.
func anyPhase(jobs []any, a, b string, key ...string) (bool, error) {
	for _, j := range jobs {
		v, err := path(j, key...)
		if err != nil {
			return false, err
		}

		if v == a || v == b {
			return true, nil
		}
	}

	return false, nil
}

// judgeE2E is the script's jq program over one Application: "<verdict>
// <message>", the verdict ok, wait or fail.
func judgeE2E(app any, exp string) (string, error) {
	opv, err := orDefault(app, nil, "status", "operationState")
	if err != nil {
		return "", err
	}

	dv := dashed(exp)

	// The sources' pinned revisions: `(.spec.sources // [.spec.source //
	// {}]) | map(.targetRevision // "")`.
	srcs, err := orDefault(app, nil, "spec", "sources")
	if err != nil {
		return "", err
	}

	if srcs == nil {
		one, err := orDefault(app, map[string]any{}, "spec", "source")
		if err != nil {
			return "", err
		}

		srcs = []any{one}
	}

	items, err := iterate(srcs)
	if err != nil {
		return "", err
	}

	pins := make([]any, 0, len(items))

	for _, s := range items {
		r, err := orDefault(s, "", "targetRevision")
		if err != nil {
			return "", err
		}

		pins = append(pins, r)
	}

	opResult, err := orDefault(opv, map[string]any{}, "syncResult")
	if err != nil {
		return "", err
	}

	synced, err := revisions(opResult)
	if err != nil {
		return "", err
	}

	syncStatus, err := orDefault(app, map[string]any{}, "status", "sync")
	if err != nil {
		return "", err
	}

	resolved, err := revisions(syncStatus)
	if err != nil {
		return "", err
	}

	opRes, err := path(opv, "syncResult", "resources")
	if err != nil {
		return "", err
	}

	hooks, err := e2eJobs(opRes, dv, func(res any) (bool, error) {
		if ok, err := fieldIs(res, "hookType", "Sync"); err != nil || !ok {
			return false, err
		}

		return fieldIs(res, "kind", "Job")
	})
	if err != nil {
		return "", err
	}

	statusRes, err := path(app, "status", "resources")
	if err != nil {
		return "", err
	}

	tracked, err := e2eJobs(statusRes, dv, func(res any) (bool, error) {
		return fieldIs(res, "kind", "Job")
	})
	if err != nil {
		return "", err
	}

	// if ($pins | index($exp)) == null
	pinned := false

	for _, p := range pins {
		if p == exp {
			pinned = true

			break
		}
	}

	if !pinned {
		j, err := joinComma(pins)
		if err != nil {
			return "", err
		}

		if j == "" {
			j = "no revision"
		}

		return "wait the Application pins " + j + ", want " + exp, nil
	}

	if opv == nil {
		return "wait the Application has no operation yet", nil
	}

	phase, err := field(opv, "phase")
	if err != nil {
		return "", err
	}

	if phase == "Failed" || phase == "Error" {
		msg, err := orDefault(opv, "no message", "message")
		if err != nil {
			return "", err
		}

		return "fail the last operation " + interp(phase) + ": " + interp(msg), nil
	}

	if phase != "Succeeded" {
		p, err := orDefault(opv, "unknown", "phase")
		if err != nil {
			return "", err
		}

		return "wait the last operation is " + interp(p), nil
	}

	if len(synced) == 0 || !sameRevisions(synced, resolved) {
		sj, err := joinComma(synced)
		if err != nil {
			return "", err
		}

		if sj == "" {
			sj = "no revision"
		}

		rj, err := joinComma(resolved)
		if err != nil {
			return "", err
		}

		if rj == "" {
			rj = "no revision"
		}

		return "wait the last operation synced " + sj + ", the Application resolves " + rj, nil
	}

	if len(hooks) > 0 {
		all, err := allPhase(hooks, "Succeeded", "hookPhase")
		if err != nil {
			return "", err
		}

		if all {
			names, err := jobNames(hooks)
			if err != nil {
				return "", err
			}

			return "ok operation Succeeded at " + exp + ", hook Jobs: " + names, nil
		}

		bad, err := anyPhase(hooks, "Failed", "Error", "hookPhase")
		if err != nil {
			return "", err
		}

		list, err := namesAndPhases(hooks, "hookPhase")
		if err != nil {
			return "", err
		}

		if bad {
			return "fail a hook Job did not succeed: " + list, nil
		}

		return "wait a hook Job is still running: " + list, nil
	}

	if len(tracked) > 0 {
		all, err := allPhase(tracked, "Healthy", "health", "status")
		if err != nil {
			return "", err
		}

		if all {
			names, err := jobNames(tracked)
			if err != nil {
				return "", err
			}

			return "ok operation Succeeded at " + exp + ", tracked Job: " + names, nil
		}

		bad, err := anyPhase(tracked, "Degraded", "Degraded", "health", "status")
		if err != nil {
			return "", err
		}

		list, err := namesAndPhases(tracked, "health", "status")
		if err != nil {
			return "", err
		}

		if bad {
			return "fail the tracked Job did not succeed: " + list, nil
		}

		return "wait the tracked Job is not complete: " + list, nil
	}

	return "wait the Application has no e2e Job for " + dv + " yet", nil
}
