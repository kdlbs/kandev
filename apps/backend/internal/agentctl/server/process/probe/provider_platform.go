package probe

import (
	"bytes"
	"encoding/binary"
	"time"
)

// KERN_PROCARGS2 contains argc, the executable path, padding, argv, then env.
// Arguments can look like markers, so inspect only complete environment entries.
func processEnvironmentMatches(data []byte, name, value string) bool {
	matches, _ := processEnvironmentEntryMatches(data, name, value)
	return matches
}

func processEnvironmentEntryMatches(data []byte, name, value string) (bool, bool) {
	if len(data) < 4 || name == "" || value == "" {
		return false, false
	}
	argc := binary.NativeEndian.Uint32(data)
	_, args, ok := bytes.Cut(data[4:], []byte{0})
	if !ok || argc == 0 || uint64(argc) > uint64(len(args)) {
		return false, false
	}
	args = bytes.TrimLeft(args, "\x00")
	for range argc {
		_, args, ok = bytes.Cut(args, []byte{0})
		if !ok {
			return false, false
		}
	}
	args = bytes.TrimLeft(args, "\x00")
	prefix := []byte(name + "=")
	available := false
	for len(args) > 0 {
		field, remaining, complete := bytes.Cut(args, []byte{0})
		if !complete {
			return false, false
		}
		if len(field) == 0 {
			args = remaining
			continue
		}
		if bytes.IndexByte(field, '=') <= 0 {
			return false, false
		}
		available = true
		if foundValue, found := bytes.CutPrefix(field, prefix); found {
			return string(foundValue) == value, true
		}
		args = remaining
	}
	return false, available
}

func providerArgsMatch(data []byte, owner string) bool {
	return processEnvironmentMatches(data, ProviderWorkloadEnvKey, owner)
}

// A Windows job retains descendants even after their parent exits.
func providerJobResult(members []processInfo, root int, start time.Time) Result {
	if root <= 0 || start.IsZero() || !agentProcessPresent(members, root) {
		return ResultUnknown
	}
	for _, p := range members {
		if p.PID == root {
			continue
		}
		if p.StartTime.IsZero() {
			return ResultUnknown
		}
		if providerWorkloadMatches(p, start) {
			return ResultLive
		}
	}
	return ResultSettled
}
