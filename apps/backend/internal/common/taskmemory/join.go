package taskmemory

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// SliceName is the systemd user slice that holds the local task memory pool.
const SliceName = "kandev-tasks.slice"

const (
	scopeNamePrefix       = "kandev-task"
	joinTimeout           = 2 * time.Second
	membershipPollPeriod  = 10 * time.Millisecond
	oomScoreAdjPreference = 500
)

// ErrUnavailable reports a task memory operation that this platform cannot run.
var ErrUnavailable = errors.New("task memory pool unavailable")

// Reason identifies why a host cannot use the task memory pool.
type Reason string

const (
	ReasonUnsupportedPlatform Reason = "unsupported_platform"
	ReasonCgroupV2Missing     Reason = "cgroup_v2_missing"
	ReasonUserManagerMissing  Reason = "user_manager_missing"
	ReasonLingerDisabled      Reason = "linger_disabled"
	ReasonSetupFailed         Reason = "setup_failed"
)

// Outcome reports the result of joining the task memory pool.
type Outcome struct {
	Mode       Mode
	LimitBytes uint64
	Inherited  bool
	Joined     bool
	Reason     Reason
	Err        error
}

// unitClient is the systemd user manager surface used by the pool.
type unitClient interface {
	SetSliceLimits(ctx context.Context, slice string, limits Limits) error
	StartScope(ctx context.Context, unit, slice string, pids []int) error
	StopUnit(ctx context.Context, unit string) error
	Close() error
}

type poolEnv struct {
	slice          string
	procRoot       string
	cgroupRoot     string
	lingerDir      string
	username       string
	uid            int
	socketPath     string
	supported      bool
	dial           func(context.Context, string) (unitClient, error)
	ownerPID       int
	joinTimeout    time.Duration
	membershipPoll time.Duration
}

var killPreference atomic.Bool

// SetKillPreference controls whether task processes in this process are marked
// as preferred OOM kill targets and SIGKILL exits are checked for memory events.
func SetKillPreference(enabled bool) {
	killPreference.Store(enabled)
}

// KillPreferenceEnabled reports whether task processes prefer OOM kills.
func KillPreferenceEnabled() bool {
	return killPreference.Load()
}

// PreferOOMKill writes oom_score_adj=500 for pid when kill preference is on.
func PreferOOMKill(pid int) {
	if !KillPreferenceEnabled() || pid <= 0 {
		return
	}
	writeOOMScoreAdj(pid, oomScoreAdjPreference)
}

// Join joins this process to the local task memory pool.
func Join(ctx context.Context, cfg *Config) Outcome {
	return joinWithEnv(ctx, platformEnv(SliceName), cfg)
}

// Availability returns the reason the local pool is unavailable, or empty when
// its prerequisites are present.
func Availability() Reason {
	return availability(platformEnv(SliceName))
}

// ApplyLimit applies the local pool memory limit. Unlimited lifts the limit.
func ApplyLimit(ctx context.Context, limitBytes uint64) error {
	return applyLimitWithEnv(ctx, platformEnv(SliceName), limitBytes)
}

func applyLimitWithEnv(ctx context.Context, env poolEnv, limitBytes uint64) error {
	if !env.supported {
		return ErrUnavailable
	}
	if limitBytes == 0 || limitBytes == Unlimited {
		limitBytes = Unlimited
	}
	ctx, cancel := context.WithTimeout(ctx, joinTimeout)
	defer cancel()
	return applyLimits(ctx, env, LimitsFor(limitBytes))
}

// ProcessInPool reports whether pid is in the local task memory slice.
func ProcessInPool(pid int) bool {
	env := platformEnv(SliceName)
	if !env.supported || pid <= 0 {
		return false
	}
	path, err := readCgroupV2Path(env.procRoot, fmt.Sprintf("%d", pid))
	return err == nil && cgroupPathContainsSlice(path, SliceName)
}

// OOMKillCount returns oom_kill from the memory.events of this process's cgroup.
func OOMKillCount() (uint64, error) {
	env := platformEnv(SliceName)
	if !env.supported {
		return 0, ErrUnavailable
	}
	return env.readOwnKillCount()
}

// SliceKillCount returns oom_kill from the memory.events of the local task slice.
func SliceKillCount() (uint64, error) {
	env := platformEnv(SliceName)
	if !env.supported {
		return 0, ErrUnavailable
	}
	return env.readSliceKillCount(SliceName)
}

// AttachProcess moves pid and its existing descendants into a delegated scope
// in the local task slice.
func AttachProcess(ctx context.Context, pid int) error {
	return attachProcessWithEnv(ctx, platformEnv(SliceName), pid)
}

func attachProcessWithEnv(ctx context.Context, env poolEnv, pid int) error {
	if !env.supported {
		return ErrUnavailable
	}
	if pid <= 0 {
		return fmt.Errorf("attach process: invalid pid %d", pid)
	}
	pids, err := collectProcessTree(env.procRoot, pid)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, joinTimeout)
	defer cancel()
	client, err := env.dial(ctx, env.socketPath)
	if err != nil {
		return err
	}
	defer func() { _ = client.Close() }()
	return client.StartScope(ctx, scopeUnitName(pid), env.slice, pids)
}

// LingerEnableCommand returns the command a user runs to allow the pool's
// systemd scopes to outlive their login session.
func LingerEnableCommand() string {
	return "sudo loginctl enable-linger " + currentUsername()
}

func currentUsername() string {
	if current, err := user.Current(); err == nil && current.Username != "" {
		return current.Username
	}
	if name := os.Getenv("USER"); name != "" {
		return name
	}
	return strconv.Itoa(os.Getuid())
}

func joinWithEnv(ctx context.Context, env poolEnv, cfg *Config) Outcome {
	outcome := Outcome{Mode: ModeOff}
	if cfg == nil || !cfg.Enabled() {
		return outcome
	}
	if cfg.Mode != "" {
		outcome.Mode = cfg.Mode
	}
	if !env.supported {
		outcome.Reason = ReasonUnsupportedPlatform
		return outcome
	}
	limits, limitsErr := limitsForConfig(env, cfg)
	if limitsErr == nil {
		outcome.LimitBytes = limits.MemoryMax
	}
	if env.inOwnCgroup(env.slice) {
		outcome.Inherited = true
		return outcome
	}
	if reason := availability(env); reason != "" {
		outcome.Reason = reason
		return outcome
	}
	if limitsErr != nil {
		outcome.Reason = ReasonSetupFailed
		outcome.Err = limitsErr
		return outcome
	}
	return joinPool(ctx, env, limits, outcome)
}

func joinPool(ctx context.Context, env poolEnv, limits Limits, outcome Outcome) Outcome {
	timeout := env.joinTimeout
	if timeout <= 0 {
		timeout = joinTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	client, err := env.dial(ctx, env.socketPath)
	if err != nil {
		return failedOutcome(outcome, err)
	}
	defer func() { _ = client.Close() }()
	if err := client.SetSliceLimits(ctx, env.slice, limits); err != nil {
		return failedOutcome(outcome, err)
	}
	pid := env.ownerPID
	if pid <= 0 {
		pid = os.Getpid()
	}
	if err := client.StartScope(ctx, scopeUnitName(pid), env.slice, []int{pid}); err != nil {
		return failedOutcome(outcome, err)
	}
	if !waitForMembership(ctx, env) {
		return failedOutcome(outcome, errors.New("timed out waiting for pool membership"))
	}
	outcome.Joined = true
	return outcome
}

func failedOutcome(outcome Outcome, err error) Outcome {
	outcome.Reason = ReasonSetupFailed
	outcome.Err = err
	return outcome
}

func limitsForConfig(env poolEnv, cfg *Config) (Limits, error) {
	switch cfg.Mode {
	case ModeCustom:
		if cfg.LimitBytes == 0 {
			return Limits{}, errors.New("task memory custom mode requires a positive byte limit")
		}
		return LimitsFor(cfg.LimitBytes), nil
	case ModeAutomatic:
		usable, err := usableMemory(env.procRoot, env.cgroupRoot)
		if err != nil {
			return Limits{}, err
		}
		return AutomaticLimits(usable), nil
	default:
		return Limits{}, fmt.Errorf("unknown task memory mode %q", cfg.Mode)
	}
}

func applyLimits(ctx context.Context, env poolEnv, limits Limits) error {
	client, err := env.dial(ctx, env.socketPath)
	if err != nil {
		return err
	}
	defer func() { _ = client.Close() }()
	return client.SetSliceLimits(ctx, env.slice, limits)
}

func availability(env poolEnv) Reason {
	if !env.supported {
		return ReasonUnsupportedPlatform
	}
	if !cgroupV2Available(env) {
		return ReasonCgroupV2Missing
	}
	if _, err := os.Stat(env.socketPath); err != nil {
		return ReasonUserManagerMissing
	}
	if _, err := os.Stat(filepath.Join(env.lingerDir, env.username)); err != nil {
		return ReasonLingerDisabled
	}
	return ""
}

func cgroupV2Available(env poolEnv) bool {
	if _, err := readCgroupV2Path(env.procRoot, "self"); err != nil {
		return false
	}
	controllers, err := readTrimmedFile(filepath.Join(env.cgroupRoot, "cgroup.controllers"))
	if err != nil || !containsField(controllers, "memory") {
		return false
	}
	managerControllers, err := readTrimmedFile(userManagerCgroupControllers(env))
	if err != nil {
		return true
	}
	return containsField(managerControllers, "memory")
}

func userManagerCgroupControllers(env poolEnv) string {
	return filepath.Join(
		env.cgroupRoot,
		"user.slice",
		fmt.Sprintf("user-%d.slice", env.uid),
		fmt.Sprintf("user@%d.service", env.uid),
		"cgroup.controllers",
	)
}

func readTrimmedFile(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(data)), nil
}

func containsField(fields, wanted string) bool {
	for _, field := range strings.Fields(fields) {
		if field == wanted {
			return true
		}
	}
	return false
}

func waitForMembership(ctx context.Context, env poolEnv) bool {
	interval := env.membershipPoll
	if interval <= 0 {
		interval = membershipPollPeriod
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		if env.inOwnCgroup(env.slice) {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-ticker.C:
		}
	}
}

func (e poolEnv) inOwnCgroup(slice string) bool {
	path, err := readCgroupV2Path(e.procRoot, "self")
	return err == nil && cgroupPathContainsSlice(path, slice)
}

func cgroupPathContainsSlice(cgroupPath, slice string) bool {
	for _, segment := range strings.Split(cgroupPath, "/") {
		if segment == slice {
			return true
		}
	}
	return false
}

func scopeUnitName(pid int) string {
	return fmt.Sprintf("%s-%d.scope", scopeNamePrefix, pid)
}

func (e poolEnv) readOwnKillCount() (uint64, error) {
	path, err := readCgroupV2Path(e.procRoot, "self")
	if err != nil {
		return 0, err
	}
	return readOOMKillCountFile(filepath.Join(cgroupDir(e.cgroupRoot, path), "memory.events"))
}

func (e poolEnv) readSliceKillCount(slice string) (uint64, error) {
	dir, err := e.sliceCgroupDir(slice)
	if err != nil {
		return 0, err
	}
	return readOOMKillCountFile(filepath.Join(dir, "memory.events"))
}

func (e poolEnv) sliceCgroupDir(slice string) (string, error) {
	if path, err := readCgroupV2Path(e.procRoot, "self"); err == nil {
		if dir := cgroupPathThroughSlice(e.cgroupRoot, path, slice); dir != "" {
			return dir, nil
		}
	}
	dir := filepath.Join(
		e.cgroupRoot,
		"user.slice",
		fmt.Sprintf("user-%d.slice", e.uid),
		fmt.Sprintf("user@%d.service", e.uid),
	)
	for _, ancestor := range sliceAncestors(slice) {
		dir = filepath.Join(dir, ancestor)
	}
	return dir, nil
}

// sliceAncestors expands systemd's dash-nested slice hierarchy: a-b-c.slice
// lives at a.slice/a-b.slice/a-b-c.slice.
func sliceAncestors(slice string) []string {
	base := strings.TrimSuffix(slice, ".slice")
	parts := strings.Split(base, "-")
	ancestors := make([]string, 0, len(parts))
	for index := range parts {
		ancestors = append(ancestors, strings.Join(parts[:index+1], "-")+".slice")
	}
	return ancestors
}

func cgroupPathThroughSlice(cgroupRoot, cgroupPath, slice string) string {
	segments := strings.Split(strings.TrimPrefix(cgroupPath, "/"), "/")
	for i, segment := range segments {
		if segment == slice {
			return filepath.Join(cgroupRoot, filepath.Join(segments[:i+1]...))
		}
	}
	return ""
}

func readOOMKillCountFile(path string) (uint64, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[0] == "oom_kill" {
			var count uint64
			if _, err := fmt.Sscanf(fields[1], "%d", &count); err != nil {
				return 0, fmt.Errorf("parse oom_kill in %s: %w", path, err)
			}
			return count, nil
		}
	}
	return 0, fmt.Errorf("oom_kill missing from %s", path)
}
