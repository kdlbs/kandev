//go:build darwin

package probe

import (
	"encoding/binary"
	"fmt"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// darwinZombieStat is kinfo_proc.kp_proc.p_stat's SZOMB value (BSD
// sys/proc.h) — the process finished exiting but has not yet been reaped by
// its parent. Excluded per D5.
const darwinZombieStat = 5

type darwinProcessTableReader struct{}

func platformProcessTableReader() processTableReader {
	return darwinProcessTableReader{}
}

func currentProcessGroupID() (int, error) {
	return unix.Getpgid(0)
}

func (darwinProcessTableReader) Resolution() time.Duration {
	// kinfo_proc.kp_proc.p_starttime is a struct timeval — already
	// microsecond-resolution wall-clock, the same clock domain as
	// time.Now(), so no boot-anchor translation is needed (unlike Linux).
	return time.Microsecond
}

func (darwinProcessTableReader) ReadProcessTable() ([]processInfo, error) {
	procs, err := unix.SysctlKinfoProcSlice("kern.proc.all")
	if err != nil {
		return nil, fmt.Errorf("probe: sysctl kern.proc.all: %w", err)
	}

	table := make([]processInfo, 0, len(procs))
	for _, p := range procs {
		table = append(table, processInfo{
			PID:            int(p.Proc.P_pid),
			PPID:           int(p.Eproc.Ppid),
			PGID:           int(p.Eproc.Pgid),
			Name:           unix.ByteSliceToString(p.Proc.P_comm[:]),
			StartTimeDatum: p.Proc.P_starttime.Nano(),
			StartTime:      time.Unix(p.Proc.P_starttime.Sec, int64(p.Proc.P_starttime.Usec)*1000),
			Zombie:         p.Proc.P_stat == darwinZombieStat,
		})
	}
	return table, nil
}

func (darwinProcessTableReader) ReadCommandLine(pid int) ([]string, error) {
	data, err := unix.SysctlRaw("kern.procargs2", pid)
	if err != nil {
		return nil, fmt.Errorf("probe: sysctl kern.procargs2 for pid %d: %w", pid, err)
	}
	if len(data) < 4 {
		return nil, fmt.Errorf("probe: malformed kern.procargs2 for pid %d", pid)
	}
	argc := int(binary.NativeEndian.Uint32(data[:4]))
	values := strings.Split(string(data[4:]), "\x00")
	if argc < 1 || argc > 4096 {
		return nil, fmt.Errorf("probe: malformed argv for pid %d", pid)
	}
	offset := 0
	for offset < len(values) && values[offset] == "" {
		offset++
	}
	if offset >= len(values) {
		return nil, fmt.Errorf("probe: missing executable path for pid %d", pid)
	}
	offset++
	for offset < len(values) && values[offset] == "" {
		offset++
	}
	if argc > len(values)-offset {
		return nil, fmt.Errorf("probe: incomplete argv for pid %d", pid)
	}
	args := append([]string(nil), values[offset:offset+argc]...)
	if len(args) == 0 || args[0] == "" {
		return nil, fmt.Errorf("probe: empty argv for pid %d", pid)
	}
	return args, nil
}

func (darwinProcessTableReader) HasProviderWorkloadID(pid int, owner string) (bool, error) {
	data, err := unix.SysctlRaw("kern.procargs2", pid)
	if err != nil {
		return false, err
	}
	matches, available := processEnvironmentEntryMatches(data, ProviderWorkloadEnvKey, owner)
	if !available {
		return false, errProcessEnvironmentUnavailable
	}
	return matches, nil
}

func (darwinProcessTableReader) StartTimeDatum(pid int) (int64, error) {
	p, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil {
		return 0, err
	}
	return p.Proc.P_starttime.Nano(), nil
}
