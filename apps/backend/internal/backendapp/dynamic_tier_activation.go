package backendapp

import (
	"context"
	"os"
	"strings"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/common/logger"
)

const (
	retiredDynamicProfileTiersKey    = "features.dynamicProfileTiers"
	retiredDynamicProfileTiersEnvVar = "KANDEV_FEATURES_DYNAMIC_PROFILE_TIERS"
)

type dynamicTierActivationMigrator interface {
	MigrateDynamicTierActivations(ctx context.Context, priorEnabled, priorKnown bool) error
}

func migrateDynamicProfileTierActivations(
	ctx context.Context, cfg *config.Config, repos *Repositories, log *logger.Logger,
) error {
	if repos == nil || repos.AgentSettings == nil {
		return nil
	}
	migrator, ok := repos.AgentSettings.(dynamicTierActivationMigrator)
	if !ok {
		return nil
	}
	priorEnabled, priorKnown := priorDynamicProfileTiersSetting(ctx, cfg, repos, log)
	return migrator.MigrateDynamicTierActivations(ctx, priorEnabled, priorKnown)
}

// priorDynamicProfileTiersSetting recovers the last effective value of the
// retired tiers toggle before its key became inert: explicit environment over
// the persisted override row over the selected YAML configuration file over
// the shipped profile default (off). A store read error leaves the state
// unknown so affected profiles stay flat and ask for review instead of
// activating unexpectedly.
func priorDynamicProfileTiersSetting(
	ctx context.Context, cfg *config.Config, repos *Repositories, log *logger.Logger,
) (bool, bool) {
	if raw, ok := os.LookupEnv(retiredDynamicProfileTiersEnvVar); ok {
		return parseRetiredFlagValue(raw), true
	}
	if repos != nil && repos.RuntimeFlags != nil {
		overrides, err := repos.RuntimeFlags.ListOverrides(ctx)
		if err != nil {
			if log != nil {
				log.Warn("could not read retired dynamic profile tiers override; saved tiers require review",
					zap.Error(err))
			}
			return false, false
		}
		if value, ok := overrides[retiredDynamicProfileTiersKey]; ok {
			return value, true
		}
	}
	if value, ok := cfg.LegacyDynamicProfileTiers(); ok {
		return value, true
	}
	return false, true
}

func parseRetiredFlagValue(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case e2eEnabledValue, "1", "yes", "on":
		return true
	default:
		return false
	}
}
