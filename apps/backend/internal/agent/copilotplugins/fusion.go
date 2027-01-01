package copilotplugins

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/common/managednpm"
)

var fusionTierID = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,39}$`)

// FusionTiers reads the CLI's accepted spellings, not account entitlements.
func FusionTiers(ctx context.Context, runner Runner, launch LaunchContext) []string {
	command := slices.Clone(launch.RuntimeCommand)
	if launch.validate() != nil || managednpm.PrepareNPMProjectPrefix(command) != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	command = append(command, "help", "config")
	if runner == nil {
		runner = ExecRunner{toolchainOnly: true}
	}
	result, err := runner.Run(ctx, command, nil, launch.WorkDir)
	if err != nil || result.Truncated || result.ExitCode != 0 {
		return nil
	}
	return parseFusionTiers(string(result.Stdout))
}

func parseFusionTiers(help string) []string {
	var tiers []string
	for line := range strings.SplitSeq(help, "\n") {
		body, ok := strings.CutPrefix(strings.TrimSpace(line), "`fusionTier`: ")
		if !ok {
			continue
		}
		_, list, found := strings.Cut(body, ": ")
		if !found || tiers != nil || !strings.HasSuffix(list, ".") {
			return nil
		}
		list = strings.ReplaceAll(strings.TrimSuffix(list, "."), ", or ", ", ")
		for item := range strings.SplitSeq(list, ", ") {
			id := strings.Trim(item, `"`)
			if item != `"`+id+`"` || !fusionTierID.MatchString(id) || slices.Contains(tiers, id) || len(tiers) >= 12 {
				return nil
			}
			tiers = append(tiers, id)
		}
	}
	return tiers
}
