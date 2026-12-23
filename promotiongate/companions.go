package promotiongate

// The promoted-companions check of a Kargo Stage: the promoted-version check
// for the companions of kind chart, in a fixed number of slots. A platform
// that renders the check's objects itself cannot know the names a company
// gives its companions; it knows the slots. One AnalysisTemplate therefore
// takes [CompanionSlots] arguments, each `<repository>@<version>` or empty,
// and every filled one is judged as a chart of its own repository.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

// CompanionSlots is the number of slots: COMPANION_1 to COMPANION_3.
const CompanionSlots = 3

// PromotedCompanionsConfig is the promoted-companions check's input.
type PromotedCompanionsConfig struct {
	// Check is what every slot shares (APPS, ARGOCD_NAMESPACE,
	// WAIT_SECONDS, POLL_SECONDS and where the API is); its chart and
	// expected version are each slot's. WaitSeconds is one wait for all
	// slots together.
	Check PromotedVersionConfig
	// Slots are COMPANION_1 and on: `<repository>@<version>`, or empty.
	Slots [CompanionSlots]string
}

// PromotedCompanionsConfigFromEnv reads the check's environment. Every
// variable must be set, a slot's to the empty string when it is unused; a
// missing or malformed one is an [ExitError] with [ExitUsage].
func PromotedCompanionsConfigFromEnv(lookup func(string) (string, bool)) (PromotedCompanionsConfig, error) {
	var cfg PromotedCompanionsConfig

	slots := map[string]string{}
	var errs []error

	for i := range cfg.Slots {
		name := fmt.Sprintf("COMPANION_%d", i+1)

		v, ok := lookup(name)
		if !ok {
			errs = append(errs, fmt.Errorf("%s: parameter not set", name))
		}

		slots[name], cfg.Slots[i] = v, v
	}

	// The shared part is the promoted-version check's, less its chart.
	check, err := PromotedVersionConfigFromEnv(func(name string) (string, bool) {
		switch name {
		case "CHART_REPO", "CHART_NAME", "EXPECTED":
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

	for i := range cfg.Slots {
		if _, _, err := companionSlot(cfg.Slots[i]); err != nil {
			errs = append(errs, fmt.Errorf("COMPANION_%d: %w", i+1, err))
		}
	}

	if err := errors.Join(errs...); err != nil {
		return cfg, exitf(ExitUsage, err)
	}

	return cfg, nil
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
// chart, in slot order, within one wait: nil when every filled slot is live,
// the first failing slot's error otherwise.
func PromotedCompanions(ctx context.Context, cfg PromotedCompanionsConfig) error {
	now := cfg.Check.Now
	if now == nil {
		now = time.Now
	}

	var out io.Writer = os.Stdout
	if cfg.Check.Out != nil {
		out = cfg.Check.Out
	}

	started := now().Unix()

	for i, slot := range cfg.Slots {
		repo, version, err := companionSlot(slot)
		if err != nil {
			return exitf(ExitUsage, fmt.Errorf("COMPANION_%d: %w", i+1, err))
		}

		if repo == "" {
			_, _ = fmt.Fprintf(out, "slot %d: unused\n", i+1)

			continue
		}

		_, _ = fmt.Fprintf(out, "slot %d: %s\n", i+1, slot)

		check := cfg.Check
		check.ChartRepo, check.ChartName, check.ArtifactRef, check.Expected = repo, "", "", version
		check.WaitSeconds = max(0, cfg.Check.WaitSeconds-(now().Unix()-started))

		if err := PromotedVersion(ctx, check); err != nil {
			return err
		}
	}

	return nil
}
