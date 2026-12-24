package cliflags

import (
	"errors"
	"regexp"
	"strings"

	"github.com/kandev/kandev/internal/agent/settings/models"
)

var ErrFusionConflict = errors.New("remove conflicting model, tier or reasoning effort overrides to use Copilot Fusion with Auto in ACP mode")

var fusionTierID = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,39}$`)

func isFusionPreset(args []string) bool {
	return len(args) == 6 && args[0] == "--model" && args[1] == "fusion" && args[2] == "--fusion-tier" &&
		fusionTierID.MatchString(args[3]) && args[4] == "--reasoning-effort" && args[5] == "none"
}

func hasModelOverride(args []string) bool {
	for _, arg := range args {
		key, _, _ := strings.Cut(arg, "=")
		switch key {
		case "--model", "--fusion-tier", "--auto-tier", "--reasoning-effort", "--":
			return true
		}
	}
	return false
}

// Only a whole preset entry belongs to the profile picker. Other custom
// commands retain their previous semantics unless they conflict with it.
func ValidateFusion(flags []models.CLIFlag, model string, options map[string]string, passthrough bool, extra ...string) error {
	presets := 0
	conflict := hasModelOverride(extra)
	for _, flag := range flags {
		if !flag.Enabled {
			continue
		}
		args, err := Tokenise(flag.Flag)
		if err != nil {
			// Preserve the existing malformed-argument policy for non-Fusion profiles.
			conflict = true
			continue
		}
		if isFusionPreset(args) {
			presets++
			continue
		}
		conflict = conflict || hasModelOverride(args)
	}
	if presets == 0 {
		return nil
	}
	if presets > 1 || conflict || model != "auto" || options["reasoning_effort"] != "" || passthrough {
		return ErrFusionConflict
	}
	return nil
}
