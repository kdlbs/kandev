package taskmemory

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

type limitsCall struct {
	slice  string
	limits Limits
}

type startCall struct {
	unit  string
	slice string
	pids  []int
}

type fakeUnitClient struct {
	setCalls   []limitsCall
	startCalls []startCall
	stopCalls  []string
	failSet    error
	failStart  error
	onStart    func(unit, slice string)
}

func (f *fakeUnitClient) SetSliceLimits(_ context.Context, slice string, limits Limits) error {
	f.setCalls = append(f.setCalls, limitsCall{slice: slice, limits: limits})
	return f.failSet
}

func (f *fakeUnitClient) StartScope(_ context.Context, unit, slice string, pids []int) error {
	f.startCalls = append(f.startCalls, startCall{unit: unit, slice: slice, pids: append([]int(nil), pids...)})
	if f.failStart != nil {
		return f.failStart
	}
	if f.onStart != nil {
		f.onStart(unit, slice)
	}
	return nil
}

func (f *fakeUnitClient) StopUnit(_ context.Context, unit string) error {
	f.stopCalls = append(f.stopCalls, unit)
	return nil
}

func (f *fakeUnitClient) Close() error { return nil }

// @covers AC-EXECUTORS-TASK-MEMORY-003.1, AC-EXECUTORS-TASK-MEMORY-003.2,
// @covers AC-EXECUTORS-TASK-MEMORY-003.4, AC-EXECUTORS-TASK-MEMORY-003.5
func TestJoinOutcomes(t *testing.T) {
	const testSlice = "kandev-test.slice"
	const testPID = 4242
	autoLimit := 12 * GiB
	tests := []struct {
		name           string
		cfg            *Config
		setup          func(t *testing.T, env *poolEnv, fake *fakeUnitClient)
		wantInherited  bool
		wantJoined     bool
		wantReason     Reason
		wantLimit      uint64
		wantDial       int
		wantSetCalls   int
		wantStartCalls int
		wantSetLimits  *Limits
		wantErrNonNil  bool
	}{
		{
			name: "success",
			cfg:  &Config{Mode: ModeAutomatic},
			setup: func(t *testing.T, env *poolEnv, fake *fakeUnitClient) {
				fake.onStart = func(unit, slice string) {
					writeTestFile(t, filepath.Join(env.procRoot, "self", "cgroup"),
						"0::/user.slice/user-1000.slice/user@1000.service/"+slice+"/"+unit+"\n")
				}
			},
			wantJoined:     true,
			wantLimit:      autoLimit,
			wantDial:       1,
			wantSetCalls:   1,
			wantStartCalls: 1,
			wantSetLimits:  &Limits{MemoryMax: autoLimit, MemorySwapMax: autoLimit / 2},
		},
		{
			name: "inherited pool",
			cfg:  &Config{Mode: ModeCustom, LimitBytes: 3 * GiB},
			setup: func(t *testing.T, env *poolEnv, fake *fakeUnitClient) {
				writeTestFile(t, filepath.Join(env.procRoot, "self", "cgroup"),
					"0::/user.slice/user-1000.slice/user@1000.service/"+testSlice+"/kandev-task-1.scope\n")
				_ = os.Remove(env.socketPath)
				_ = os.Remove(filepath.Join(env.lingerDir, env.username))
			},
			wantInherited: true,
			wantLimit:     3 * GiB,
		},
		{
			name: "missing user manager",
			cfg:  &Config{Mode: ModeAutomatic},
			setup: func(t *testing.T, env *poolEnv, fake *fakeUnitClient) {
				_ = os.Remove(env.socketPath)
			},
			wantReason: ReasonUserManagerMissing,
			wantLimit:  autoLimit,
		},
		{
			name: "lingering off",
			cfg:  &Config{Mode: ModeAutomatic},
			setup: func(t *testing.T, env *poolEnv, fake *fakeUnitClient) {
				_ = os.Remove(filepath.Join(env.lingerDir, env.username))
			},
			wantReason: ReasonLingerDisabled,
			wantLimit:  autoLimit,
		},
		{
			name: "cgroup v2 missing",
			cfg:  &Config{Mode: ModeAutomatic},
			setup: func(t *testing.T, env *poolEnv, fake *fakeUnitClient) {
				_ = os.Remove(filepath.Join(env.cgroupRoot, "cgroup.controllers"))
			},
			wantReason: ReasonCgroupV2Missing,
			wantLimit:  autoLimit,
		},
		{
			name: "memory controller not delegated",
			cfg:  &Config{Mode: ModeAutomatic},
			setup: func(t *testing.T, env *poolEnv, fake *fakeUnitClient) {
				writeTestFile(t, userManagerCgroupControllers(*env), "cpu pids")
			},
			wantReason: ReasonCgroupV2Missing,
			wantLimit:  autoLimit,
		},
		{
			name: "refused set properties",
			cfg:  &Config{Mode: ModeAutomatic},
			setup: func(t *testing.T, env *poolEnv, fake *fakeUnitClient) {
				fake.failSet = errors.New("refused")
			},
			wantReason:    ReasonSetupFailed,
			wantLimit:     autoLimit,
			wantDial:      1,
			wantSetCalls:  1,
			wantErrNonNil: true,
		},
		{
			name: "refused start scope",
			cfg:  &Config{Mode: ModeAutomatic},
			setup: func(t *testing.T, env *poolEnv, fake *fakeUnitClient) {
				fake.failStart = errors.New("refused")
			},
			wantReason:     ReasonSetupFailed,
			wantLimit:      autoLimit,
			wantDial:       1,
			wantSetCalls:   1,
			wantStartCalls: 1,
			wantErrNonNil:  true,
		},
		{
			name: "membership not confirmed",
			cfg:  &Config{Mode: ModeAutomatic},
			setup: func(t *testing.T, env *poolEnv, fake *fakeUnitClient) {
				env.joinTimeout = 25 * time.Millisecond
			},
			wantReason:     ReasonSetupFailed,
			wantLimit:      autoLimit,
			wantDial:       1,
			wantSetCalls:   1,
			wantStartCalls: 1,
			wantErrNonNil:  true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			env, fake, dials := newJoinTestEnv(t, testSlice, testPID)
			if tc.setup != nil {
				tc.setup(t, &env, fake)
			}
			outcome := joinWithEnv(context.Background(), env, tc.cfg)
			if outcome.Joined != tc.wantJoined || outcome.Inherited != tc.wantInherited ||
				outcome.Reason != tc.wantReason || outcome.LimitBytes != tc.wantLimit {
				t.Fatalf("outcome = %+v, want joined=%t inherited=%t reason=%q limit=%d",
					outcome, tc.wantJoined, tc.wantInherited, tc.wantReason, tc.wantLimit)
			}
			if (outcome.Err != nil) != tc.wantErrNonNil {
				t.Fatalf("outcome.Err = %v, want error=%t", outcome.Err, tc.wantErrNonNil)
			}
			if *dials != tc.wantDial || len(fake.setCalls) != tc.wantSetCalls || len(fake.startCalls) != tc.wantStartCalls {
				t.Fatalf("calls dial=%d set=%d start=%d, want %d/%d/%d",
					*dials, len(fake.setCalls), len(fake.startCalls),
					tc.wantDial, tc.wantSetCalls, tc.wantStartCalls)
			}
			if tc.wantSetLimits != nil {
				want := limitsCall{slice: testSlice, limits: *tc.wantSetLimits}
				if fake.setCalls[0] != want {
					t.Fatalf("SetSliceLimits call = %+v, want %+v", fake.setCalls[0], want)
				}
				wantStart := startCall{unit: scopeUnitName(testPID), slice: testSlice, pids: []int{testPID}}
				if !reflect.DeepEqual(fake.startCalls[0], wantStart) {
					t.Fatalf("StartScope call = %+v, want %+v", fake.startCalls[0], wantStart)
				}
			}
		})
	}
}

// @covers AC-EXECUTORS-TASK-MEMORY-003.4
func TestPreferOOMKillWritesOnlyWhenEnabled(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("oom_score_adj is Linux-only")
	}
	previous := KillPreferenceEnabled()
	t.Cleanup(func() { SetKillPreference(previous) })

	cmd := exec.Command("sleep", "30")
	if err := cmd.Start(); err != nil {
		t.Fatalf("start child: %v", err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	path := fmt.Sprintf("/proc/%d/oom_score_adj", cmd.Process.Pid)
	initial, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read initial oom_score_adj: %v", err)
	}

	SetKillPreference(false)
	PreferOOMKill(cmd.Process.Pid)
	afterOff, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read oom_score_adj after disabled call: %v", err)
	}
	if string(afterOff) != string(initial) {
		t.Fatalf("disabled PreferOOMKill changed oom_score_adj from %q to %q", initial, afterOff)
	}

	SetKillPreference(true)
	PreferOOMKill(cmd.Process.Pid)
	afterOn, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read oom_score_adj after enabled call: %v", err)
	}
	if strings.TrimSpace(string(afterOn)) != "500" {
		t.Fatalf("enabled PreferOOMKill set oom_score_adj to %q, want 500", afterOn)
	}
}

func TestSliceKillCountReadsNestedSliceFromOutside(t *testing.T) {
	env, _, _ := newJoinTestEnv(t, SliceName, 4242)
	nested := filepath.Join(
		env.cgroupRoot, "user.slice", "user-1000.slice", "user@1000.service",
		"kandev.slice", "kandev-tasks.slice",
	)
	writeTestFile(t, filepath.Join(nested, "memory.events"),
		"low 0\nhigh 0\nmax 0\noom 0\noom_kill 4\noom_group_kill 0\n")

	gotDir, err := env.sliceCgroupDir(SliceName)
	if err != nil {
		t.Fatalf("sliceCgroupDir() error = %v", err)
	}
	if gotDir != nested {
		t.Fatalf("sliceCgroupDir() = %q, want %q", gotDir, nested)
	}
	count, err := env.readSliceKillCount(SliceName)
	if err != nil {
		t.Fatalf("readSliceKillCount() error = %v", err)
	}
	if count != 4 {
		t.Fatalf("readSliceKillCount() = %d, want 4", count)
	}
}

func TestCollectProcessTreeIncludesExistingDescendants(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("procfs process tree is Linux-only")
	}
	procRoot := t.TempDir()
	writeStat := func(pid, ppid int) {
		writeTestFile(t, filepath.Join(procRoot, fmt.Sprintf("%d", pid), "stat"),
			fmt.Sprintf("%d (proc %d) S %d 100 100 0\n", pid, pid, ppid))
	}
	writeStat(100, 1)
	writeStat(200, 100)
	writeStat(300, 100)
	writeStat(400, 200)
	writeStat(500, 1)

	got, err := collectProcessTree(procRoot, 100)
	if err != nil {
		t.Fatalf("collectProcessTree() error = %v", err)
	}
	want := []int{100, 200, 300, 400}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("collectProcessTree() = %v, want %v", got, want)
	}
}

func TestJoinOffMakesNoSystemdCalls(t *testing.T) {
	for _, cfg := range []*Config{nil, {Mode: ModeOff}} {
		env, fake, dials := newJoinTestEnv(t, "kandev-test.slice", 4242)
		_ = os.Remove(env.socketPath)
		_ = os.Remove(filepath.Join(env.lingerDir, env.username))
		outcome := joinWithEnv(context.Background(), env, cfg)
		if outcome.Joined || outcome.Inherited || outcome.Reason != "" || outcome.Mode != ModeOff {
			t.Fatalf("off outcome = %+v", outcome)
		}
		if *dials != 0 || len(fake.setCalls) != 0 || len(fake.startCalls) != 0 {
			t.Fatalf("off made systemd calls dial=%d set=%d start=%d", *dials, len(fake.setCalls), len(fake.startCalls))
		}
	}
}

func newJoinTestEnv(t *testing.T, slice string, ownerPID int) (poolEnv, *fakeUnitClient, *int) {
	t.Helper()
	base := t.TempDir()
	env := poolEnv{
		slice:          slice,
		procRoot:       filepath.Join(base, "proc"),
		cgroupRoot:     filepath.Join(base, "cgroup"),
		lingerDir:      filepath.Join(base, "linger"),
		username:       "worker",
		uid:            1000,
		socketPath:     filepath.Join(base, "systemd-private"),
		supported:      true,
		ownerPID:       ownerPID,
		joinTimeout:    time.Second,
		membershipPoll: 2 * time.Millisecond,
	}
	writeTestFile(t, filepath.Join(env.procRoot, "self", "cgroup"),
		"0::/user.slice/user-1000.slice/session-1.scope\n")
	writeTestFile(t, filepath.Join(env.procRoot, "meminfo"), "MemTotal:       16777216 kB\n")
	writeTestFile(t, filepath.Join(env.cgroupRoot, "cgroup.controllers"), "cpu memory pids\n")
	writeTestFile(t, userManagerCgroupControllers(env), "cpu memory pids\n")
	writeTestFile(t, env.socketPath, "socket")
	writeTestFile(t, filepath.Join(env.lingerDir, env.username), "")
	fake := &fakeUnitClient{}
	dials := 0
	env.dial = func(context.Context, string) (unitClient, error) {
		dials++
		return fake, nil
	}
	return env, fake, &dials
}
