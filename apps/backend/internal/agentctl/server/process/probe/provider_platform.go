package probe

import (
	"bytes"
	"encoding/binary"
	"time"
)

// KERN_PROCARGS2 contains argc, the executable path, padding, argv, then env.
// Arguments can look like markers, so inspect only complete environment entries.
func providerArgsMatch(data []byte, owner string) bool {
	if len(data) < 4 || owner == "" {
		return false
	}
	argc := binary.NativeEndian.Uint32(data)
	_, args, ok := bytes.Cut(data[4:], []byte{0})
	if !ok || argc == 0 || uint64(argc) > uint64(len(args)) {
		return false
	}
	args = bytes.TrimLeft(args, "\x00")
	for range argc {
		_, args, ok = bytes.Cut(args, []byte{0})
		if !ok {
			return false
		}
	}
	prefix := []byte(ProviderWorkloadEnvKey + "=")
	for len(args) > 0 {
		field, remaining, complete := bytes.Cut(args, []byte{0})
		if !complete || len(field) == 0 {
			return false
		}
		if value, found := bytes.CutPrefix(field, prefix); found {
			return string(value) == owner
		}
		args = remaining
	}
	return false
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
