package taskmemory

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	// GiB is one gibibyte.
	GiB uint64 = 1 << 30
	// Unlimited is the systemd value that removes a memory limit.
	Unlimited uint64 = ^uint64(0)
)

// Mode selects how the task memory pool limit is sized.
type Mode string

const (
	ModeOff       Mode = "off"
	ModeAutomatic Mode = "automatic"
	ModeCustom    Mode = "custom"
)

// Config is the task memory startup contract for one helper process.
type Config struct {
	Mode       Mode   `json:"mode"`
	LimitBytes uint64 `json:"limitBytes,omitempty"`
}

// Enabled reports whether this configuration asks for a task memory pool.
func (c Config) Enabled() bool {
	return c.Mode != "" && c.Mode != ModeOff
}

// Validate checks a startup contract before it crosses a process boundary.
func (c Config) Validate() error {
	switch c.Mode {
	case "", ModeOff:
		if c.LimitBytes != 0 {
			return fmt.Errorf("task memory limit requires custom mode")
		}
		return nil
	case ModeAutomatic:
		if c.LimitBytes != 0 {
			return fmt.Errorf("task memory automatic mode must not set a byte limit")
		}
		return nil
	case ModeCustom:
		if c.LimitBytes == 0 {
			return fmt.Errorf("task memory custom mode requires a positive byte limit")
		}
		return nil
	default:
		return fmt.Errorf("unknown task memory mode %q", c.Mode)
	}
}

// Limits are the memory values applied to the task slice.
type Limits struct {
	MemoryMax     uint64
	MemorySwapMax uint64
}

// LimitsFor returns the slice limits for a memory limit. A limit of Unlimited
// lifts both limits; otherwise swap is half of the memory limit.
func LimitsFor(memoryMax uint64) Limits {
	if memoryMax == Unlimited {
		return Limits{MemoryMax: Unlimited, MemorySwapMax: Unlimited}
	}
	return Limits{MemoryMax: memoryMax, MemorySwapMax: memoryMax / 2}
}

// AutomaticLimits returns the Automatic slice limits for usable memory.
func AutomaticLimits(usableBytes uint64) Limits {
	reserve := usableBytes / 4
	if reserve < 4*GiB {
		reserve = 4 * GiB
	}
	if reserve > 8*GiB {
		reserve = 8 * GiB
	}
	if half := usableBytes / 2; reserve > half {
		reserve = half
	}
	return LimitsFor(usableBytes - reserve)
}

// UsableMemory returns the smaller of physical memory and finite ancestor
// cgroup memory limits for the current process.
func UsableMemory() (uint64, error) {
	env := platformEnv(SliceName)
	if !env.supported {
		return 0, ErrUnavailable
	}
	return usableMemory(env.procRoot, env.cgroupRoot)
}

func usableMemory(procRoot, cgroupRoot string) (uint64, error) {
	memTotal, err := readMemTotal(filepath.Join(procRoot, "meminfo"))
	if err != nil {
		return 0, err
	}
	usable := memTotal
	cgroupPath, err := readCgroupV2Path(procRoot, "self")
	if err != nil {
		return usable, nil
	}
	for _, dir := range cgroupPathChain(cgroupRoot, cgroupPath) {
		limit, finite, err := readFiniteUintFile(filepath.Join(dir, "memory.max"))
		if err != nil {
			return 0, err
		}
		if finite && limit < usable {
			usable = limit
		}
	}
	return usable, nil
}

func readMemTotal(path string) (uint64, error) {
	file, err := os.Open(path)
	if err != nil {
		return 0, fmt.Errorf("read memory total: %w", err)
	}
	defer func() { _ = file.Close() }()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 2 || fields[0] != "MemTotal:" {
			continue
		}
		value, err := strconv.ParseUint(fields[1], 10, 64)
		if err != nil {
			return 0, fmt.Errorf("parse MemTotal: %w", err)
		}
		unit := uint64(1024)
		if len(fields) >= 3 && fields[2] != "kB" {
			return 0, fmt.Errorf("unsupported MemTotal unit %q", fields[2])
		}
		return value * unit, nil
	}
	if err := scanner.Err(); err != nil {
		return 0, fmt.Errorf("read memory total: %w", err)
	}
	return 0, errors.New("MemTotal missing from meminfo")
}

func readCgroupV2Path(procRoot, pid string) (string, error) {
	data, err := os.ReadFile(filepath.Join(procRoot, pid, "cgroup"))
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(data), "\n") {
		parts := strings.SplitN(line, ":", 3)
		if len(parts) == 3 && parts[0] == "0" && parts[1] == "" {
			return parts[2], nil
		}
	}
	return "", errors.New("cgroup v2 path missing")
}

func cgroupPathChain(cgroupRoot, cgroupPath string) []string {
	var dirs []string
	current := cgroupPath
	for {
		dirs = append(dirs, cgroupDir(cgroupRoot, current))
		if current == "/" || current == "" {
			break
		}
		current = filepath.ToSlash(filepath.Dir(current))
		if current == "." {
			current = "/"
		}
	}
	return dirs
}

func cgroupDir(cgroupRoot, cgroupPath string) string {
	return filepath.Join(cgroupRoot, filepath.FromSlash(strings.TrimPrefix(cgroupPath, "/")))
}

func readFiniteUintFile(path string) (uint64, bool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return 0, false, nil
		}
		return 0, false, err
	}
	value := strings.TrimSpace(string(data))
	if value == "max" {
		return 0, false, nil
	}
	parsed, err := strconv.ParseUint(value, 10, 64)
	if err != nil {
		return 0, false, fmt.Errorf("parse %s: %w", path, err)
	}
	return parsed, true, nil
}
