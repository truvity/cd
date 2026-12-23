package promotiongate

// The promoted-companions check of a Kargo Stage: the promoted-version check
// for the companions of kind chart, in a fixed number of slots. A platform
// that renders the check's objects itself cannot know the names a company
// gives its companions; it knows the slots. One AnalysisTemplate therefore
// takes [CompanionSlots] arguments, each `<repository>@<version>` or empty,
// and every filled one is judged as a chart of its own repository, on the
// one Application the platform names for that slot (COMPANION_<n>_APP). What
// a Stage passes never says which Application is read.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"time"
)

// CompanionSlots is the number of slots: COMPANION_1 to COMPANION_3.
const CompanionSlots = 3

// applicationName is an object name of Kubernetes, and so one segment of the
// API's path.
var applicationName = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?(\.[a-z0-9]([-a-z0-9]*[a-z0-9])?)*$`)

// PromotedCompanionsConfig is the promoted-companions check's input.
type PromotedCompanionsConfig struct {
	// Check is what every slot shares (ARGOCD_NAMESPACE, WAIT_SECONDS,
	// POLL_SECONDS and where the API is); its Application, chart and
	// expected version are each slot's. WaitSeconds is one wait for all
	// slots together.
	Check PromotedVersionConfig
	// Apps are COMPANION_1_APP and on: the slot's Application, or empty for
	// a slot the platform does not give, which may then not be filled.
	Apps [CompanionSlots]string
	// Slots are COMPANION_1 and on: `<repository>@<version>`, or empty.
	Slots [CompanionSlots]string
}

// PromotedCompanionsConfigFromEnv reads the check's environment. Every
// variable must be set, a slot's to the empty string when it is unused; a
// missing or malformed one, and a filled slot without an Application, is an
// [ExitError] with [ExitUsage].
func PromotedCompanionsConfigFromEnv(lookup func(string) (string, bool)) (PromotedCompanionsConfig, error) {
	var (
		cfg  PromotedCompanionsConfig
		errs []error
	)

	set := func(name string) string {
		v, ok := lookup(name)
		if !ok {
			errs = append(errs, fmt.Errorf("%s: parameter not set", name))
		}

		return v
	}

	for i := range cfg.Slots {
		cfg.Slots[i] = set(fmt.Sprintf("COMPANION_%d", i+1))
		cfg.Apps[i] = set(fmt.Sprintf("COMPANION_%d_APP", i+1))
	}

	// The shared part is the promoted-version check's, less what is a slot's.
	check, err := PromotedVersionConfigFromEnv(func(name string) (string, bool) {
		switch name {
		case "APPS", "CHART_REPO", "CHART_NAME", "EXPECTED":
			return "", true
		case "ARTIFACT_REF":
			return "", false
		}

		return lookup(name)
	})
	cfg.Check = check

	if err != nil {
		errs = append(errs, err)
	}

	if _, err := cfg.companions(); err != nil {
		errs = append(errs, err)
	}

	if err := errors.Join(errs...); err != nil {
		return cfg, exitf(ExitUsage, err)
	}

	return cfg, nil
}

// companion is one slot's content; the zero value is an unused slot.
type companion struct{ app, repo, version string }

// companions is every filled slot with its Application, or what is wrong
// with any of them.
func (cfg PromotedCompanionsConfig) companions() ([CompanionSlots]companion, error) {
	var (
		out  [CompanionSlots]companion
		errs []error
	)

	for i, slot := range cfg.Slots {
		app := cfg.Apps[i]
		if app != "" && (len(app) > 253 || !applicationName.MatchString(app)) {
			errs = append(errs, fmt.Errorf("COMPANION_%d_APP: %q is not the name of an Application", i+1, app))
		}

		repo, version, err := companionSlot(slot)
		if err != nil {
			errs = append(errs, fmt.Errorf("COMPANION_%d: %w", i+1, err))
		}

		if repo == "" {
			continue
		}

		if app == "" {
			errs = append(errs, fmt.Errorf("COMPANION_%d is %q, and COMPANION_%d_APP names no Application for it", i+1, slot, i+1))
		}

		out[i] = companion{app: app, repo: repo, version: version}
	}

	return out, errors.Join(errs...)
}

// companionSlot splits a slot's `<repository>@<version>`; both empty for an
// unused slot. Anything else, an empty version included, is an error: only a
// slot with nothing in it is skipped.
func companionSlot(v string) (repo, version string, err error) {
	if v == "" {
		return "", "", nil
	}

	at := strings.LastIndexByte(v, '@')
	if at <= 0 || at == len(v)-1 {
		return "", "", fmt.Errorf("%q is not <repository>@<version>", v)
	}

	return v[:at], v[at+1:], nil
}

// PromotedCompanions judges each filled slot as [PromotedVersion] judges a
// chart, on the slot's Application alone, in slot order, within one wait:
// nil when every filled slot is live, the first failing slot's error
// otherwise. No Application is read unless every slot is well formed.
func PromotedCompanions(ctx context.Context, cfg PromotedCompanionsConfig) error {
	companions, err := cfg.companions()
	if err != nil {
		return exitf(ExitUsage, err)
	}

	now := cfg.Check.Now
	if now == nil {
		now = time.Now
	}

	var out io.Writer = os.Stdout
	if cfg.Check.Out != nil {
		out = cfg.Check.Out
	}

	started := now().Unix()

	for i, c := range companions {
		if c.repo == "" {
			_, _ = fmt.Fprintf(out, "slot %d: unused\n", i+1)

			continue
		}

		_, _ = fmt.Fprintf(out, "slot %d: %s on %s\n", i+1, cfg.Slots[i], c.app)

		check := cfg.Check
		check.Apps, check.ChartRepo, check.ChartName, check.ArtifactRef, check.Expected = c.app, c.repo, "", "", c.version
		check.WaitSeconds = max(0, cfg.Check.WaitSeconds-(now().Unix()-started))

		if err := PromotedVersion(ctx, check); err != nil {
			return err
		}
	}

	return nil
}
