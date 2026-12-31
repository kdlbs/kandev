//go:build linux

package taskmemory

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

const (
	integrationEnabledEnv    = "KANDEV_TASKMEMORY_INTEGRATION"
	integrationRoleEnv       = "KANDEV_TASKMEMORY_TEST_ROLE"
	integrationAllocBytesEnv = "KANDEV_TASKMEMORY_TEST_ALLOC_BYTES"
	integrationAttachPIDEnv  = "KANDEV_TASKMEMORY_TEST_ATTACH_PIDFILE"
	integrationSliceEnv      = "KANDEV_TASKMEMORY_TEST_SLICE"
	integrationReadyEnv      = "KANDEV_TASKMEMORY_TEST_READY"
	integrationReleaseEnv    = "KANDEV_TASKMEMORY_TEST_RELEASE"
	integrationLimitBytes    = 512 << 20

	roleHelper       = "helper"
	roleAllocator    = "allocator"
	roleAttachParent = "attach-parent"
)

// @covers AC-EXECUTORS-TASK-MEMORY-001.4, AC-EXECUTORS-TASK-MEMORY-002.1
func TestPoolKillsOversizedChildOnly(t *testing.T) {
	if os.Getenv(integrationEnabledEnv) != "1" {
		t.Skip("set KANDEV_TASKMEMORY_INTEGRATION=1 to run the task memory pool integration test")
	}
	// Each re-executed process has exactly one role. Only a process without a
	// role starts the scenario, so a child can never start it again.
	switch role := os.Getenv(integrationRoleEnv); role {
	case "":
		runPoolIntegrationParent(t)
	case roleHelper:
		runPoolIntegrationHelper(t)
	case roleAllocator:
		runOversizedAllocation()
	case roleAttachParent:
		runAttachParentFixture()
	default:
		t.Fatalf("unknown integration role %q", role)
	}
}

func runPoolIntegrationParent(t *testing.T) {
	slice := fmt.Sprintf("kandevtest%dx%d.slice", os.Getpid(), time.Now().UnixNano())
	if slice == SliceName {
		t.Fatal("integration test must never use the production slice name")
	}
	env := platformEnv(slice)
	coordination := t.TempDir()
	readyPath := filepath.Join(coordination, "ready")
	releasePath := filepath.Join(coordination, "release")
	helper := exec.Command(os.Args[0], "-test.run=^TestPoolKillsOversizedChildOnly$")
	helper.Env = append(
		os.Environ(),
		integrationEnabledEnv+"=1",
		integrationRoleEnv+"="+roleHelper,
		integrationSliceEnv+"="+slice,
		integrationReadyEnv+"="+readyPath,
		integrationReleaseEnv+"="+releasePath,
	)
	var output bytes.Buffer
	helper.Stdout = &output
	helper.Stderr = &output
	if err := helper.Start(); err != nil {
		t.Fatalf("start integration helper: %v", err)
	}
	helperPID := helper.Process.Pid
	waitDone := make(chan error, 1)
	go func() { waitDone <- helper.Wait() }()

	cleaned := false
	waited := false
	cleanup := func() {
		if cleaned {
			return
		}
		cleaned = true
		_ = stopTestUnit(env, scopeUnitName(helperPID))
		_ = stopTestUnit(env, slice)
	}
	t.Cleanup(func() {
		if !waited {
			_ = helper.Process.Kill()
			<-waitDone
			waited = true
		}
		cleanup()
	})

	waitForHelperReady(t, readyPath, waitDone, &waited, &output)
	sliceDir, err := env.sliceCgroupDir(slice)
	if err != nil {
		t.Fatalf("resolve slice cgroup: %v", err)
	}
	info, err := os.Stat(sliceDir)
	if err != nil || !info.IsDir() {
		t.Fatalf("slice cgroup %s missing while helper is alive: %v", sliceDir, err)
	}
	if _, err := env.readSliceKillCount(slice); err != nil {
		t.Fatalf("read slice kill count from outside while helper is alive: %v", err)
	}
	verifyAttachOutsideProcesses(t, env, slice, coordination)
	if err := os.WriteFile(releasePath, []byte("go"), 0o600); err != nil {
		t.Fatalf("release integration helper: %v", err)
	}

	select {
	case err := <-waitDone:
		waited = true
		if err != nil {
			t.Fatalf("integration helper failed: %v\n%s", err, output.String())
		}
	case <-time.After(45 * time.Second):
		_ = helper.Process.Kill()
		<-waitDone
		waited = true
		t.Fatalf("integration helper timed out\n%s", output.String())
	}

	if err := stopTestUnit(env, scopeUnitName(helperPID)); err != nil && !isNoSuchUnit(err) {
		t.Errorf("stop helper scope: %v", err)
	}
	if err := stopTestUnit(env, slice); err != nil && !isNoSuchUnit(err) {
		t.Errorf("stop test slice: %v", err)
	}
	cleaned = true
	requirePathRemoved(t, sliceDir)
}

func waitForHelperReady(
	t *testing.T,
	readyPath string,
	waitDone <-chan error,
	waited *bool,
	output *bytes.Buffer,
) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, err := os.Stat(readyPath); err == nil {
			return
		}
		select {
		case err := <-waitDone:
			*waited = true
			if err != nil {
				t.Fatalf("integration helper failed before joining: %v\n%s", err, output.String())
			}
			t.Fatalf("integration helper exited before joining the slice\n%s", output.String())
		default:
		}
		if time.Now().After(deadline) {
			t.Fatalf("integration helper did not report readiness\n%s", output.String())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func runPoolIntegrationHelper(t *testing.T) {
	slice := os.Getenv(integrationSliceEnv)
	if slice == "" || slice == SliceName {
		t.Fatalf("helper requires a unique non-production slice, got %q", slice)
	}
	env := platformEnv(slice)
	if env.inOwnCgroup(slice) {
		t.Fatalf("helper unexpectedly already in slice %q", slice)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	client, err := env.dial(ctx, env.socketPath)
	if err != nil {
		t.Fatalf("dial user manager: %v", err)
	}
	limits := Limits{MemoryMax: integrationLimitBytes, MemorySwapMax: 0}
	if err := client.SetSliceLimits(ctx, slice, limits); err != nil {
		_ = client.Close()
		t.Fatalf("set slice limits: %v", err)
	}
	selfScope := scopeUnitName(os.Getpid())
	if err := client.StartScope(ctx, selfScope, slice, []int{os.Getpid()}); err != nil {
		_ = client.Close()
		t.Fatalf("start helper scope: %v", err)
	}
	_ = client.Close()
	if !waitForMembership(ctx, env) {
		t.Fatalf("helper did not enter slice %q; cgroup unavailable", slice)
	}
	readyPath := os.Getenv(integrationReadyEnv)
	releasePath := os.Getenv(integrationReleaseEnv)
	if readyPath == "" || releasePath == "" {
		t.Fatal("helper is missing integration coordination paths")
	}
	if err := os.WriteFile(readyPath, []byte("ready"), 0o600); err != nil {
		t.Fatalf("write ready file: %v", err)
	}
	waitForTestFile(t, releasePath, 10*time.Second)

	sliceBefore, err := env.readSliceKillCount(slice)
	if err != nil {
		t.Fatalf("read slice kill count before: %v", err)
	}
	ownBefore, ownBeforeErr := env.readOwnKillCount()

	small := exec.Command("sleep", "60")
	small.Stdout = nil
	small.Stderr = nil
	if err := small.Start(); err != nil {
		t.Fatalf("start small child: %v", err)
	}
	smallPID := small.Process.Pid
	smallReaped := false
	t.Cleanup(func() {
		if smallReaped {
			return
		}
		_ = small.Process.Kill()
		_ = small.Wait()
	})

	large := exec.Command(os.Args[0], "-test.run=^TestPoolKillsOversizedChildOnly$")
	large.Env = append(os.Environ(), integrationRoleEnv+"="+roleAllocator)
	var largeOutput bytes.Buffer
	large.Stdout = &largeOutput
	large.Stderr = &largeOutput
	if err := large.Start(); err != nil {
		t.Fatalf("start large child: %v", err)
	}
	largeDone := make(chan error, 1)
	go func() { largeDone <- large.Wait() }()
	largeReaped := false
	t.Cleanup(func() {
		if largeReaped {
			return
		}
		_ = large.Process.Kill()
		<-largeDone
	})

	var largeErr error
	select {
	case largeErr = <-largeDone:
		largeReaped = true
	case <-time.After(30 * time.Second):
		_ = large.Process.Kill()
		<-largeDone
		largeReaped = true
		t.Fatalf("large child was not stopped by the pool limit\n%s", largeOutput.String())
	}
	if !killedBySIGKILL(large) {
		t.Fatalf("large child exit was not SIGKILL: err=%v state=%v\n%s", largeErr, large.ProcessState, largeOutput.String())
	}
	if !processExists(smallPID) {
		t.Fatal("small child did not survive the pool limit")
	}
	if !processExists(os.Getpid()) {
		t.Fatal("helper is not alive")
	}

	sliceAfter, err := env.readSliceKillCount(slice)
	if err != nil {
		t.Fatalf("read slice kill count after: %v", err)
	}
	if sliceAfter <= sliceBefore {
		t.Fatalf("slice kill count = %d, want greater than %d", sliceAfter, sliceBefore)
	}
	ownAfter, ownAfterErr := env.readOwnKillCount()
	if ownBeforeErr != nil || ownAfterErr != nil {
		t.Fatalf("read own cgroup kill count: before=%v after=%v", ownBeforeErr, ownAfterErr)
	}
	if ownAfter <= ownBefore {
		t.Fatalf("own cgroup kill count = %d, want greater than %d; slice count %d -> %d",
			ownAfter, ownBefore, sliceBefore, sliceAfter)
	}

	runLiveResizeCheck(t, env)

	smallReaped = true
	_ = small.Process.Kill()
	_ = small.Wait()
}

func verifyAttachOutsideProcesses(t *testing.T, env poolEnv, slice, coordination string) {
	t.Helper()
	pidFile := filepath.Join(coordination, "attach-child.pid")
	fixture := exec.Command(os.Args[0], "-test.run=^TestPoolKillsOversizedChildOnly$")
	fixture.Env = append(
		os.Environ(),
		integrationEnabledEnv+"=1",
		integrationRoleEnv+"="+roleAttachParent,
		integrationAttachPIDEnv+"="+pidFile,
	)
	var output bytes.Buffer
	fixture.Stdout = &output
	fixture.Stderr = &output
	if err := fixture.Start(); err != nil {
		t.Fatalf("start attach fixture: %v", err)
	}
	fixturePID := fixture.Process.Pid
	childPID := 0
	t.Cleanup(func() {
		if childPID > 0 {
			_ = syscall.Kill(childPID, syscall.SIGKILL)
		}
		if fixture.ProcessState == nil && fixture.Process != nil {
			_ = fixture.Process.Kill()
			_ = fixture.Wait()
		}
		_ = stopTestUnit(env, scopeUnitName(fixturePID))
	})
	waitForTestFile(t, pidFile, 10*time.Second)
	rawPID, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatalf("read attach child pid: %v", err)
	}
	childPID, err = strconv.Atoi(strings.TrimSpace(string(rawPID)))
	if err != nil || childPID <= 0 {
		t.Fatalf("attach child pid = %q (%v)", rawPID, err)
	}
	if processInTestSlice(env, fixturePID, slice) || processInTestSlice(env, childPID, slice) {
		t.Fatal("attach fixture started inside the test slice")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := attachProcessWithEnv(ctx, env, fixturePID); err != nil {
		t.Fatalf("attach process tree: %v\n%s", err, output.String())
	}
	waitForProcessesInSlice(t, env, slice, fixturePID, childPID)
	_ = syscall.Kill(childPID, syscall.SIGKILL)
	_ = fixture.Process.Kill()
	_ = fixture.Wait()
	childPID = 0
}

func processInTestSlice(env poolEnv, pid int, slice string) bool {
	path, err := readCgroupV2Path(env.procRoot, strconv.Itoa(pid))
	return err == nil && cgroupPathContainsSlice(path, slice)
}

func waitForProcessesInSlice(t *testing.T, env poolEnv, slice string, pids ...int) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		allIn := true
		for _, pid := range pids {
			if !processInTestSlice(env, pid, slice) {
				allIn = false
				break
			}
		}
		if allIn {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("processes %v did not enter slice %q", pids, slice)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func runAttachParentFixture() {
	pidFile := os.Getenv(integrationAttachPIDEnv)
	child := exec.Command("sleep", "60")
	if err := child.Start(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if err := os.WriteFile(pidFile, []byte(strconv.Itoa(child.Process.Pid)), 0o600); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	time.Sleep(60 * time.Second)
}

func runLiveResizeCheck(t *testing.T, env poolEnv) {
	t.Helper()
	applyLimit := func(limit uint64) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := applyLimitWithEnv(ctx, env, limit); err != nil {
			t.Fatalf("apply %d byte limit: %v", limit, err)
		}
	}
	const allocation = uint64(300 << 20)
	applyLimit(128 << 20)
	runAllocatorExpectKilled(t, allocation)
	applyLimit(600 << 20)
	runAllocatorExpectSuccess(t, allocation)
}

func allocatorCommand(size uint64) *exec.Cmd {
	cmd := exec.Command(os.Args[0], "-test.run=^TestPoolKillsOversizedChildOnly$")
	cmd.Env = append(
		os.Environ(),
		integrationRoleEnv+"="+roleAllocator,
		integrationAllocBytesEnv+"="+strconv.FormatUint(size, 10),
	)
	return cmd
}

func runAllocatorExpectKilled(t *testing.T, size uint64) {
	t.Helper()
	cmd := allocatorCommand(size)
	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output
	if err := cmd.Start(); err != nil {
		t.Fatalf("start allocator: %v", err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	var waitErr error
	select {
	case waitErr = <-done:
	case <-time.After(30 * time.Second):
		_ = cmd.Process.Kill()
		<-done
		t.Fatalf("allocator was not stopped by the lowered limit\n%s", output.String())
	}
	if !killedBySIGKILL(cmd) {
		t.Fatalf("allocator exit was not SIGKILL: err=%v state=%v\n%s",
			waitErr, cmd.ProcessState, output.String())
	}
}

func runAllocatorExpectSuccess(t *testing.T, size uint64) {
	t.Helper()
	cmd := allocatorCommand(size)
	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output
	if err := cmd.Start(); err != nil {
		t.Fatalf("start allocator: %v", err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("allocator failed under raised limit: %v\n%s", err, output.String())
		}
	case <-time.After(60 * time.Second):
		_ = cmd.Process.Kill()
		<-done
		t.Fatalf("allocator timed out under raised limit\n%s", output.String())
	}
}

func runOversizedAllocation() {
	total := uint64(2 << 30)
	if raw := os.Getenv(integrationAllocBytesEnv); raw != "" {
		parsed, err := strconv.ParseUint(raw, 10, 64)
		if err != nil || parsed == 0 {
			fmt.Fprintf(os.Stderr, "invalid allocation size %q: %v\n", raw, err)
			os.Exit(2)
		}
		total = parsed
	}
	const chunk = uint64(16 << 20)
	keep := make([][]byte, 0, int(total/chunk)+1)
	for allocated := uint64(0); allocated < total; allocated += chunk {
		block := make([]byte, chunk)
		for offset := 0; offset < len(block); offset += 4096 {
			block[offset] = byte(allocated>>20 + uint64(offset>>12) + 1)
		}
		keep = append(keep, block)
	}
	_ = keep
	os.Exit(0)
}

func killedBySIGKILL(cmd *exec.Cmd) bool {
	if cmd.ProcessState == nil {
		return false
	}
	status, ok := cmd.ProcessState.Sys().(syscall.WaitStatus)
	return ok && status.Signaled() && status.Signal() == syscall.SIGKILL
}

func processExists(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

func isNoSuchUnit(err error) bool {
	return strings.Contains(err.Error(), "not loaded")
}

func stopTestUnit(env poolEnv, unit string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	client, err := env.dial(ctx, env.socketPath)
	if err != nil {
		return err
	}
	defer func() { _ = client.Close() }()
	return client.StopUnit(ctx, unit)
}

func requirePathRemoved(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("slice cgroup %s was not removed", path)
}

func waitForTestFile(t *testing.T, path string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		if _, err := os.Stat(path); err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", path)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// Closing a connection while systemd is still sending signals must not end the
// process. Each round changes a unit so that signals are in flight at close.
func TestSystemdConnectionCloseIsSafe(t *testing.T) {
	if os.Getenv(integrationEnabledEnv) != "1" {
		t.Skip("set KANDEV_TASKMEMORY_INTEGRATION=1 to run the systemd connection test")
	}
	slice := fmt.Sprintf("kandevtest%dx%d.slice", os.Getpid(), time.Now().UnixNano())
	env := platformEnv(slice)
	t.Cleanup(func() { _ = stopTestUnit(env, slice) })
	for round := range 40 {
		child := exec.Command("sleep", "60")
		if err := child.Start(); err != nil {
			t.Fatal(err)
		}
		err := attachProcessWithEnv(t.Context(), env, child.Process.Pid)
		_ = child.Process.Kill()
		_ = child.Wait()
		if err != nil {
			t.Fatalf("round %d: %v", round, err)
		}
	}
}
