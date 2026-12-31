package process

import (
	"io"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentctl/server/adapter"
	"github.com/stretchr/testify/require"
)

type gatedStderrReader struct {
	started chan<- struct{}
	release <-chan struct{}
	data    []byte
	done    bool
}

func (r *gatedStderrReader) Read(p []byte) (int, error) {
	if r.done {
		return 0, io.EOF
	}
	close(r.started)
	<-r.release
	r.done = true
	return copy(p, r.data), nil
}

func (r *gatedStderrReader) Close() error { return nil }

type delayedStderrReader struct {
	reader      io.ReadCloser
	started     chan<- struct{}
	release     <-chan struct{}
	startedOnce sync.Once
}

func (r *delayedStderrReader) Read(p []byte) (int, error) {
	r.startedOnce.Do(func() { close(r.started) })
	<-r.release
	return r.reader.Read(p)
}

func (r *delayedStderrReader) Close() error { return r.reader.Close() }

func TestManagerLongRunningProcessHelper(t *testing.T) {
	if os.Getenv("KANDEV_MANAGER_LONG_RUNNING_HELPER") != "1" {
		return
	}
	select {}
}

func TestWaitForExitDoesNotWarnWhileProcessIsRunning(t *testing.T) {
	log, observed := newObservedTestLogger(t)
	cmd := exec.Command(os.Args[0], "-test.run=TestManagerLongRunningProcessHelper")
	cmd.Env = append(os.Environ(), "KANDEV_MANAGER_LONG_RUNNING_HELPER=1")
	stderr, stderrWriter, err := os.Pipe()
	if err != nil {
		t.Fatalf("stderr pipe: %v", err)
	}
	cmd.Stderr = stderrWriter
	m := &Manager{
		cmd:          cmd,
		stderr:       stderr,
		logger:       log,
		doneCh:       make(chan struct{}),
		updatesCh:    make(chan adapter.AgentEvent, 1),
		groupAliveFn: func(int) bool { return false },
	}
	m.status.Store(StatusRunning)
	t.Cleanup(func() {
		if cmd.ProcessState == nil && cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		_ = stderrWriter.Close()
		_ = stderr.Close()
		m.wg.Wait()
	})
	if err := cmd.Start(); err != nil {
		t.Fatalf("start process: %v", err)
	}
	if err := stderrWriter.Close(); err != nil {
		t.Fatalf("close parent stderr pipe: %v", err)
	}

	stderrDone := make(chan stderrReadResult, 1)
	m.wg.Add(2)
	go m.readStderr(stderrDone)
	waitDone := make(chan struct{})
	go func() {
		m.waitForExit(stderrDone)
		close(waitDone)
	}()

	timer := time.NewTimer(processStderrDrainTimeout + 100*time.Millisecond)
	defer timer.Stop()
	select {
	case <-waitDone:
		t.Fatal("waitForExit finished while the process was still running")
	case <-timer.C:
		if observedLogsContain(observed, "timed out waiting for agent stderr to drain") {
			t.Fatal("waitForExit warned about stderr while the process was still running")
		}
	}

	if err := cmd.Process.Kill(); err != nil {
		t.Fatalf("kill process: %v", err)
	}
	select {
	case <-waitDone:
	case <-time.After(time.Second):
		t.Fatal("waitForExit did not finish after process exit")
	}
	m.wg.Wait()
}

func TestWaitForExitPreservesStderrAfterProcessExit(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=TestManagerProcessExitHelper")
	cmd.Env = append(os.Environ(), "KANDEV_MANAGER_PROCESS_EXIT_HELPER=1")
	m := &Manager{
		cmd:       cmd,
		logger:    newTestLogger(t),
		doneCh:    make(chan struct{}),
		updatesCh: make(chan adapter.AgentEvent, 1),
		groupAliveFn: func(int) bool {
			return false
		},
	}
	m.status.Store(StatusRunning)
	require.NoError(t, m.startProcessPipes())
	stderrWriter, ok := cmd.Stderr.(*os.File)
	if !ok {
		t.Fatalf("cmd.Stderr = %T, want owned *os.File pipe", cmd.Stderr)
	}
	reader := m.stderr
	started := make(chan struct{})
	release := make(chan struct{})
	m.stderr = &delayedStderrReader{
		reader:  reader,
		started: started,
		release: release,
	}
	t.Cleanup(func() {
		select {
		case <-release:
		default:
			close(release)
		}
		if cmd.ProcessState == nil && cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		_ = stderrWriter.Close()
		_ = reader.Close()
		_ = m.stdin.Close()
		_ = m.stdout.Close()
		m.wg.Wait()
	})

	require.NoError(t, cmd.Start())
	require.NoError(t, stderrWriter.Close())
	stderrDone := make(chan stderrReadResult, 1)
	m.wg.Add(2)
	go m.readStderr(stderrDone)
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("stderr reader did not start")
	}

	waitDone := make(chan struct{})
	go func() {
		m.waitForExit(stderrDone)
		close(waitDone)
	}()
	drainDelay := time.NewTimer(100 * time.Millisecond)
	defer drainDelay.Stop()
	<-drainDelay.C
	close(release)
	select {
	case <-waitDone:
	case <-time.After(time.Second):
		t.Fatal("waitForExit did not finish after stderr drained")
	}
	m.wg.Wait()

	event := <-m.updatesCh
	recent, ok := event.Data["recent_stderr"].([]string)
	if !ok {
		t.Fatalf("recent_stderr = %#v", event.Data["recent_stderr"])
	}
	require.Equal(t, []string{"workspace=https://opencode.ai/workspace/wrk_private"}, recent)
}

func TestWaitForExitWaitsForStderrReaderBeforePublishingError(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	cmd := exec.Command(os.Args[0], "-test.run=TestManagerProcessExitHelper")
	cmd.Env = append(os.Environ(), "KANDEV_MANAGER_PROCESS_EXIT_HELPER=1")
	cmd.Stderr = io.Discard

	m := &Manager{
		cmd:       cmd,
		stderr:    &gatedStderrReader{started: started, release: release, data: []byte("npm error code ETARGET\n")},
		logger:    newTestLogger(t),
		doneCh:    make(chan struct{}),
		updatesCh: make(chan adapter.AgentEvent, 1),
	}
	m.status.Store(StatusRunning)
	require.NoError(t, cmd.Start())
	// m.stderr is a gated test stand-in; the subprocess writes to io.Discard.
	var releaseOnce sync.Once
	releaseReader := func() {
		releaseOnce.Do(func() { close(release) })
	}
	t.Cleanup(func() {
		releaseReader()
		if cmd.ProcessState == nil && cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		m.wg.Wait()
	})
	stderrDone := make(chan stderrReadResult, 1)
	m.wg.Add(2)
	go m.readStderr(stderrDone)

	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("stderr reader did not start")
	}

	waitDone := make(chan struct{})
	go func() {
		m.waitForExit(stderrDone)
		close(waitDone)
	}()
	select {
	case <-waitDone:
		t.Fatal("waitForExit published the exit before stderr drained")
	case <-time.After(100 * time.Millisecond):
	}

	releaseReader()
	select {
	case <-waitDone:
	case <-time.After(time.Second):
		t.Fatal("waitForExit did not finish after stderr drained")
	}
	m.wg.Wait()

	event := <-m.updatesCh
	recent, ok := event.Data["recent_stderr"].([]string)
	if !ok {
		t.Fatalf("recent_stderr = %#v", event.Data["recent_stderr"])
	}
	require.Equal(t, []string{"npm error code ETARGET"}, recent)
}

func TestManagerExitCodeHelper(t *testing.T) {
	raw := os.Getenv("KANDEV_MANAGER_EXIT_CODE_HELPER")
	if raw == "" {
		return
	}
	code, err := strconv.Atoi(raw)
	if err != nil {
		os.Exit(2)
	}
	os.Exit(code)
}

// @covers AC-EXECUTORS-TASK-MEMORY-002.2
func TestWaitForExitReportsOutOfMemory(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("task memory pool is unavailable on Windows")
	}
	tests := []struct {
		name       string
		stopping   bool
		exitCode   int
		increase   bool
		wantReport bool
	}{
		{name: "SIGKILL with kill count increase", increase: true, wantReport: true},
		{name: "SIGKILL without kill count increase", increase: false, wantReport: false},
		{name: "exit 137 with kill count increase", exitCode: 137, increase: true, wantReport: true},
		{name: "exit 137 without kill count increase", exitCode: 137, increase: false, wantReport: false},
		{name: "requested stop with kill count increase", stopping: true, increase: true, wantReport: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var killCount atomic.Uint64
			killCount.Store(7)
			cmd := fixtureCmd("sleep 30")
			if tc.exitCode != 0 {
				cmd = exec.Command(os.Args[0], "-test.run=^TestManagerExitCodeHelper$")
				cmd.Env = append(os.Environ(), "KANDEV_MANAGER_EXIT_CODE_HELPER="+strconv.Itoa(tc.exitCode))
			}
			m := &Manager{
				cmd:          cmd,
				logger:       newTestLogger(t),
				doneCh:       make(chan struct{}),
				updatesCh:    make(chan adapter.AgentEvent, 1),
				groupAliveFn: func(int) bool { return false },
				taskMemory: taskMemoryRuntime{
					enabled:      true,
					oomKillCount: func() (uint64, error) { return killCount.Load(), nil },
				},
			}
			setProcGroup(m.cmd)
			if tc.stopping {
				m.status.Store(StatusStopping)
			} else {
				m.status.Store(StatusRunning)
			}
			m.recordTaskMemoryStart()
			require.NoError(t, m.cmd.Start())
			pid := m.cmd.Process.Pid
			t.Cleanup(func() { _ = killProcessGroup(pid) })
			if tc.increase {
				killCount.Add(1)
			}

			stderrDone := make(chan stderrReadResult, 1)
			close(stderrDone)
			m.wg.Add(1)
			go m.waitForExit(stderrDone)
			if tc.exitCode == 0 {
				require.NoError(t, killProcessGroup(pid))
			}
			select {
			case <-m.doneCh:
			case <-time.After(5 * time.Second):
				t.Fatal("timed out waiting for process exit")
			}

			if tc.stopping {
				select {
				case event := <-m.updatesCh:
					t.Fatalf("requested stop published event %+v", event)
				default:
				}
				require.Nil(t, m.ExitError())
				return
			}
			event := <-m.updatesCh
			if tc.wantReport {
				require.Equal(t, "out_of_memory", event.Data["reason"])
				require.Contains(t, event.Error, "tasks ran out of memory")
				require.Contains(t, m.ExitError().Error(), "tasks ran out of memory")
				return
			}
			_, hasReason := event.Data["reason"]
			require.False(t, hasReason, "event data carried reason without memory pressure")
			require.NotContains(t, event.Error, "tasks ran out of memory")
			require.NotContains(t, m.ExitError().Error(), "tasks ran out of memory")
		})
	}
}

func TestReadStderrClosesOnlyItsGenerationChannel(t *testing.T) {
	oldDone := make(chan stderrReadResult, 1)
	replacementDone := make(chan stderrReadResult, 1)
	m := &Manager{
		stderr: io.NopCloser(strings.NewReader("old generation\n")),
		logger: newTestLogger(t),
	}
	m.wg.Add(1)
	m.readStderr(oldDone)

	select {
	case <-oldDone:
	default:
		t.Fatal("stderr reader did not signal its generation")
	}
	select {
	case <-replacementDone:
		t.Fatal("stderr reader signaled a replacement generation")
	default:
	}
}

func TestReadStderrDelayedGenerationCannotCloseReplacementChannel(t *testing.T) {
	oldStarted := make(chan struct{})
	oldRelease := make(chan struct{})
	replacementStarted := make(chan struct{})
	replacementRelease := make(chan struct{})
	oldDone := make(chan stderrReadResult, 1)
	replacementDone := make(chan stderrReadResult, 1)
	m := &Manager{
		logger: newTestLogger(t),
	}
	var oldReleaseOnce sync.Once
	var replacementReleaseOnce sync.Once
	releaseOld := func() {
		oldReleaseOnce.Do(func() { close(oldRelease) })
	}
	releaseReplacement := func() {
		replacementReleaseOnce.Do(func() { close(replacementRelease) })
	}
	t.Cleanup(func() {
		releaseOld()
		releaseReplacement()
		m.wg.Wait()
	})

	m.stderr = &gatedStderrReader{
		started: oldStarted,
		release: oldRelease,
		data:    []byte("old generation\n"),
	}
	m.wg.Add(1)
	go m.readStderr(oldDone)
	select {
	case <-oldStarted:
	case <-time.After(time.Second):
		t.Fatal("old stderr reader did not start")
	}

	// The old reader outlives the bounded drain. A replacement starts before
	// the old reader is released, which is the interleaving that used to close
	// the replacement generation's completion channel.
	m.waitForStderrDrain(oldDone)
	select {
	case <-oldDone:
		t.Fatal("old stderr reader finished before the replacement started")
	default:
	}

	m.stderr = &gatedStderrReader{
		started: replacementStarted,
		release: replacementRelease,
		data:    []byte("replacement generation\n"),
	}
	m.wg.Add(1)
	go m.readStderr(replacementDone)
	select {
	case <-replacementStarted:
	case <-time.After(time.Second):
		t.Fatal("replacement stderr reader did not start")
	}

	releaseOld()
	select {
	case <-oldDone:
	case <-time.After(time.Second):
		t.Fatal("old stderr reader did not finish after release")
	}
	select {
	case <-replacementDone:
		t.Fatal("old stderr reader closed the replacement channel")
	default:
	}

	releaseReplacement()
	select {
	case <-replacementDone:
	case <-time.After(time.Second):
		t.Fatal("replacement stderr reader did not finish after release")
	}
}

func TestReadStderrPreservesSafeManagedNpmResolutionLines(t *testing.T) {
	m := &Manager{
		stderr: io.NopCloser(strings.NewReader(strings.Join([]string{
			"npm error code ETARGET",
			"npm error notarget No matching version found for opencode-ai@1.18.18",
			"npm error path /tmp/private-path",
		}, "\n"))),
		stderrSanitizer: stderrLineSanitizerFunc(func(string) (string, bool) {
			return "", false
		}),
		logger: newTestLogger(t),
	}
	m.wg.Add(1)
	m.readStderr(make(chan stderrReadResult, 1))

	require.Equal(t, []string{
		"npm error code ETARGET",
		"npm error notarget No matching version found for opencode-ai@1.18.18",
		"npm error path <redacted>",
	}, m.GetRecentStderr())
	require.NotContains(t, strings.Join(m.GetRecentStderr(), "\n"), "/tmp/private-path")
}
