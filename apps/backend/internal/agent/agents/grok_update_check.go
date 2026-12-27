package agents

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Masterminds/semver/v3"
	"github.com/kandev/kandev/internal/agent/hostcli"
)

const grokUnifiedChannel = "unified"

var grokVersionArgs = []string{"version", "--json"}
var cursorBuildVersion = regexp.MustCompile(`^[0-9]{4}\.[0-9]{2}\.[0-9]{2}-[0-9a-f]{7,40}$`)

func parseGrokVersion(output string) (string, error) {
	var wire struct {
		CurrentVersion string
		Channel        string
	}
	if json.Unmarshal([]byte(output), &wire) != nil {
		return parseLegacyGrokVersion(strings.TrimSpace(output))
	}
	if wire.Channel == grokUnifiedChannel {
		version, _, _ := strings.Cut(wire.CurrentVersion, " ")
		if parsed, err := semver.StrictNewVersion(version); err == nil && parsed.Major() == 2 {
			return version, nil
		}
		return "", hostcli.ErrVersionNotFound
	}
	return parseLegacyGrokVersion(wire.CurrentVersion)
}

func parseLegacyGrokVersion(version string) (string, error) {
	version = strings.TrimPrefix(strings.TrimPrefix(version, "grok "), "v")
	if parsed, err := semver.StrictNewVersion(version); err == nil && parsed.Major() == 1 {
		return version, nil
	}
	return "", hostcli.ErrVersionNotFound
}

func readProviderVersion(ctx context.Context, path string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, hostcli.VersionTimeout)
	defer cancel()
	return (hostcli.ExecRunner{}).Output(ctx, append([]string{path}, args...))
}

func detectGrokVersion(ctx context.Context, path string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, hostcli.VersionTimeout)
	defer cancel()
	output, err := readProviderVersion(ctx, path, grokVersionArgs...)
	if err == nil {
		return parseGrokVersion(output)
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	output, err = readProviderVersion(ctx, path, "--version")
	if err != nil {
		return "", err
	}
	return parseLegacyGrokVersion(strings.TrimSpace(output))
}

func withGrokRuntime(ctx context.Context) (bool, string, error) {
	path, err := exec.LookPath(grokACPBin)
	if err != nil {
		return false, "", nil
	}
	version, _ := detectGrokVersion(ctx, path)
	return version != "", path, ctx.Err()
}

func (a *GrokACP) ResolveLocalRuntime(ctx context.Context) (LocalRuntimeSelection, error) {
	return resolveLocalProviderRuntime(ctx, withGrokRuntime, a.Runtime().Cmd, "set up a supported Grok CLI")
}

// ResolvePassthroughCommand returns the verified unified Grok terminal command.
func (a *GrokACP) ResolvePassthroughCommand(ctx context.Context) (Command, error) {
	path, err := exec.LookPath(grokACPBin)
	if err == nil {
		var version string
		version, err = detectGrokVersion(ctx, path)
		if err == nil && strings.HasPrefix(version, "2.") {
			return NewCommand(path), nil
		}
	}
	if ctx.Err() != nil {
		return Command{}, ctx.Err()
	}
	return Command{}, errors.New("the Grok terminal needs unified Grok 2.x; update Grok or use chat")
}

func (a *CursorACP) ResolveLocalRuntime(ctx context.Context) (LocalRuntimeSelection, error) {
	return resolveLocalProviderRuntime(ctx, withDistinctCursorRuntime, a.Runtime().Cmd, "set up a distinct Cursor CLI")
}

func resolveLocalProviderRuntime(ctx context.Context, detect DetectOption, command Command, guidance string) (LocalRuntimeSelection, error) {
	found, path, err := detect(ctx)
	if err != nil {
		return LocalRuntimeSelection{}, err
	}
	if !found {
		return LocalRuntimeSelection{}, errors.New(guidance)
	}
	args := command.Args()
	return LocalRuntimeSelection{Command: NewCommand(append([]string{path}, args[1:]...)...)}, nil
}

func withDistinctCursorRuntime(ctx context.Context) (bool, string, error) {
	path, err := exec.LookPath(cursorACPBin)
	if err != nil {
		return false, "", nil
	}
	if grokPath, err := exec.LookPath(grokACPBin); err == nil && sameExecutable(path, grokPath) {
		return false, "", nil
	}
	checkCtx, cancel := context.WithTimeout(ctx, hostcli.VersionTimeout)
	defer cancel()
	// Both probes start the Cursor runtime, so run them together.
	unified := make(chan bool, 1)
	go func() {
		output, err := readProviderVersion(checkCtx, path, grokVersionArgs...)
		version, _ := parseGrokVersion(output)
		unified <- err == nil && strings.HasPrefix(version, "2.")
	}()
	output, err := readProviderVersion(checkCtx, path, "--version")
	if err != nil || !cursorBuildVersion.MatchString(strings.TrimSpace(output)) {
		cancel()
		<-unified
		return false, "", ctx.Err()
	}
	if <-unified {
		return false, "", nil
	}
	return checkCtx.Err() == nil, path, ctx.Err()
}

func sameExecutable(left, right string) bool {
	a, errA := os.Stat(left)
	b, errB := os.Stat(right)
	return errA == nil && errB == nil && os.SameFile(a, b)
}

func (*GrokACP) NativeUpdateCheck() NativeUpdateCheckSpec {
	return NativeUpdateCheckSpec{
		Command: NewCommand(grokACPBin, "update", "--check", "--json"),
		Parse:   parseGrokUpdateCheck,
		Context: NativeUpdateCheckContext{
			Channel: &NativeUpdateCheckChannel{
				Command: NewCommand(append([]string{grokACPBin}, grokVersionArgs...)...),
				Parse:   parseGrokChannel,
			},
			EnvKeys: []string{envHome, "PATH", envXDGConfigHome},
			Sources: func(r NativeUpdateCheckResolver) NativeUpdateCheckSources {
				if r.HomeDir == "" {
					return NativeUpdateCheckSources{}
				}
				return NativeUpdateCheckSources{Files: []string{
					filepath.Join(r.HomeDir, ".grok", "config.toml"),
					filepath.Join(r.HomeDir, ".grok", "bin", grokACPBin),
				}}
			},
		},
	}
}

func parseGrokChannel(output NativeUpdateCheckOutput) string {
	var wire struct{ Channel string }
	if output.ExitCode != 0 || json.Unmarshal([]byte(output.Stdout), &wire) != nil {
		return ""
	}
	return wire.Channel
}

func parseGrokUpdateCheck(output NativeUpdateCheckOutput) NativeUpdateCheckResult {
	unknown := NativeUpdateCheckResult{State: NativeUpdateCheckStateUnknown, Reason: NativeUpdateCheckReasonUnrecognizedOutput}
	if output.ExitCode != 0 {
		unknown.Reason = NativeUpdateCheckReasonCheckFailed
		return unknown
	}
	var wire struct {
		CurrentVersion, InstalledVersion, LatestVersion string
		UpdateAvailable                                 *bool
	}
	if json.Unmarshal([]byte(output.Stdout), &wire) != nil || wire.UpdateAvailable == nil {
		return unknown
	}
	current, errCurrent := semver.StrictNewVersion(wire.CurrentVersion)
	installed, errInstalled := semver.StrictNewVersion(wire.InstalledVersion)
	latest, errLatest := semver.StrictNewVersion(wire.LatestVersion)
	if errCurrent != nil || errInstalled != nil || errLatest != nil || current.Major() != 2 || latest.Major() != 2 {
		return unknown
	}
	if !current.Equal(installed) {
		unknown.Reason = NativeUpdateCheckReasonRuntimeMismatch
		return unknown
	}
	if latest.LessThan(current) || latest.GreaterThan(current) != *wire.UpdateAvailable {
		return unknown
	}
	state := NativeUpdateCheckStateUpToDate
	if *wire.UpdateAvailable {
		state = NativeUpdateCheckStateUpdateAvailable
	}
	return NativeUpdateCheckResult{State: state, CurrentVersion: wire.CurrentVersion, LatestVersion: wire.LatestVersion, Channel: grokUnifiedChannel}
}

func (*GrokACP) HostCLI() hostcli.Spec {
	return hostcli.Spec{DisplayName: "Grok", Executable: grokACPBin, VersionArgs: grokVersionArgs, VersionParser: parseGrokVersion, VersionOnly: true}
}
