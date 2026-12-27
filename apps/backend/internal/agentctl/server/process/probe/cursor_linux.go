package probe

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
)

// ProbeCursorWorkloads handles Cursor's protected Linux process. Only the
// direct child with our launch marker and process group can substitute for
// an unreadable root environment. Detached work still uses the marker scan.
func ProbeCursorWorkloads(cmd *exec.Cmd, start time.Time, owner string) (Result, error) {
	if cmd == nil || cmd.Process == nil || owner == "" || start.IsZero() || !slices.Contains(cmd.Env, ProviderWorkloadEnvKey+"="+owner) {
		return ResultUnknown, nil
	}
	return probeCursorProcess(cmd.Process, start, owner)
}

func probeCursorProcess(process *os.Process, start time.Time, owner string) (Result, error) {
	root := process.Pid
	reader := linuxProcessTableReader{}
	marked, err := reader.HasProviderWorkloadID(root, owner)
	if !marked && !errors.Is(err, os.ErrPermission) {
		return ResultUnknown, err
	}
	group, err := syscall.Getpgid(root)
	if err != nil || group != root {
		return ResultUnknown, err
	}
	table, err := reader.ReadProcessTable()
	if err != nil {
		return ResultUnknown, err
	}
	index := slices.IndexFunc(table, func(p processInfo) bool { return p.PID == root && p.PPID == os.Getpid() && !p.Zombie })
	if index < 0 {
		return ResultUnknown, nil
	}
	services := cursorServices(table, table[index], cursorArgs)
	matches := func(p processInfo, t time.Time) bool {
		return !services[p.PID] && providerWorkloadMatches(p, t)
	}
	result, err := probeWorkloadSnapshot(providerProbeReader{reader, reader}, table, root, start, owner, matches, nil)
	if liveErr := process.Signal(syscall.Signal(0)); liveErr != nil {
		return ResultUnknown, liveErr
	}
	return result, err
}

// Recognize only the bundled worker and its exact stdio language server
// chain. Every additional descendant is checked independently.
func cursorServices(table []processInfo, root processInfo, argv func(processInfo) []string) map[int]bool {
	services := map[int]bool{}
	args := argv(root)
	if len(args) < 3 || !slices.Contains(args, "acp") {
		return services
	}
	index := slices.IndexFunc(args, func(arg string) bool { return filepath.IsAbs(arg) && strings.HasSuffix(arg, "/index.js") })
	if index < 0 {
		return services
	}
	script := args[index]
	worker := []string{filepath.Join(filepath.Dir(script), "node"), script, "worker-server"}
	workers := map[int]bool{}
	launchers := map[int]bool{}
	for _, p := range transitiveDescendants(table, root.PID) {
		if p.Zombie {
			continue
		}
		switch {
		case p.PPID == root.PID && slices.Equal(argv(p), worker):
			workers[p.PID] = true
		case workers[p.PPID] && slices.Equal(argv(p), []string{"npm exec typescript-language-server --stdio"}):
			launchers[p.PID] = true
			continue
		case launchers[p.PPID] && cursorTypeScriptServer(argv(p)):
			services[p.PPID] = true
		default:
			continue
		}
		services[p.PID] = true
	}
	return services
}

func cursorTypeScriptServer(args []string) bool {
	return len(args) == 3 && args[0] == "node" && filepath.IsAbs(args[1]) &&
		strings.HasSuffix(args[1], "/node_modules/.bin/typescript-language-server") && args[2] == "--stdio"
}

func cursorArgs(p processInfo) []string {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", p.PID))
	if err != nil {
		return nil
	}
	ticks, err := readLinuxStartTicks(p.PID)
	if err != nil || ticks != p.StartTimeDatum {
		return nil
	}
	return strings.Split(string(bytes.TrimRight(data, "\x00")), "\x00")
}
