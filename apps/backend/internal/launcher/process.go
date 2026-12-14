package launcher

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/common/winproc"
)

const capturedOutputLimit = 64 * 1024

// Keep this above the backend's serial graceful-shutdown budgets so the
// launcher does not preempt agent/session cleanup that is still in progress.
const managedProcessShutdownGrace = 75 * time.Second
const managedProcessForceKillWait = 2 * time.Second

var launcherShutdownDebug atomic.Bool
var launcherStatusOutput io.Writer = os.Stderr
var launcherExit = os.Exit
var errSupervisorShuttingDown = errors.New("process supervisor is shutting down")

type gracefulSignalScope string

const (
	gracefulSignalRootOnly    gracefulSignalScope = "root-only"
	gracefulSignalTreeWide    gracefulSignalScope = "tree-wide"
	gracefulSignalUnsupported gracefulSignalScope = "unsupported"
)

type processSupervisor struct {
	mu           sync.Mutex
	children     []*managedProcess
	stopping     bool
	shutdownOnce sync.Once
	shutdownCode int
}

type managedProcess struct {
	label           string
	cmd             *exec.Cmd
	processTree     managedProcessTree
	gracefulPIDFile string
	exitCode        int
	exited          bool
	mu              sync.Mutex
	done            chan struct{}
}

type managedProcessTree interface {
	terminateAndWait(context.Context) (bool, error)
}

type managedProcessShutdownResult struct {
	label           string
	pid             int
	duration        time.Duration
	graceful        bool
	forceKilled     bool
	exitStatusKnown bool
	exitCode        int
	err             error
}

type shutdownSummary struct {
	graceful    int
	forceKilled int
	failed      int
}

func newSupervisor() *processSupervisor {
	return &processSupervisor{}
}

func setLauncherShutdownDebug(enabled bool) {
	launcherShutdownDebug.Store(enabled)
}

func shutdownDebugf(format string, args ...interface{}) {
	if !launcherShutdownDebug.Load() {
		return
	}
	fmt.Fprintf(os.Stderr, "[kandev] [SHUTDOWN-DEBUG] "+format+"\n", args...)
}

func launcherInfof(format string, args ...interface{}) {
	_, _ = fmt.Fprintf(launcherStatusOutput, "[kandev] "+format+"\n", args...)
}

func (s *processSupervisor) add(proc *managedProcess) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.children = append(s.children, proc)
	shutdownDebugf("supervisor add child pid=%d total_children=%d", proc.cmd.Process.Pid, len(s.children))
}

func (s *processSupervisor) shutdown(reason string) int {
	s.shutdownOnce.Do(func() {
		s.shutdownCode = s.runShutdown(reason)
	})
	return s.shutdownCode
}

func (s *processSupervisor) runShutdown(reason string) int {
	children := s.beginShutdown()
	start := time.Now()
	launcherInfof("graceful shutdown started (reason=%s, timeout=%s, processes=%d)",
		reason, managedProcessShutdownGrace, len(children))
	shutdownDebugf("launcher shutdown begin reason=%q launcher_pid=%d children=%d", reason, os.Getpid(), len(children))
	results := make([]managedProcessShutdownResult, len(children))
	var wg sync.WaitGroup
	for i, child := range children {
		wg.Add(1)
		go func(i int, child *managedProcess) {
			defer wg.Done()
			results[i] = child.kill()
		}(i, child)
	}
	wg.Wait()
	logShutdownComplete(time.Since(start), results)
	shutdownDebugf("launcher shutdown complete reason=%q", reason)
	return shutdownExitCode(results)
}

func (s *processSupervisor) forceKillAll(reason string) []managedProcessShutdownResult {
	children := s.beginShutdown()
	shutdownDebugf("launcher force kill begin reason=%q launcher_pid=%d children=%d", reason, os.Getpid(), len(children))
	results := make([]managedProcessShutdownResult, len(children))
	var wg sync.WaitGroup
	for i, child := range children {
		wg.Add(1)
		go func(i int, child *managedProcess) {
			defer wg.Done()
			results[i] = child.forceKill(reason)
		}(i, child)
	}
	wg.Wait()
	shutdownDebugf("launcher force kill complete reason=%q", reason)
	return results
}

func (s *processSupervisor) beginShutdown() []*managedProcess {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stopping = true
	return append([]*managedProcess(nil), s.children...)
}

func (s *processSupervisor) attachSignals() {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt, syscall.SIGTERM)
	// The parent's Windows stop request has its own channel so it can start
	// shutdown but never counts as the second signal that forces a kill.
	cooperative := make(chan os.Signal, 1)
	stopLocal, err := winproc.ListenForShutdown(cooperative)
	if err != nil {
		launcherInfof("cooperative shutdown listener unavailable: %v", err)
		stopLocal = func() {}
	}
	shutdownDebugf("launcher signal handler armed launcher_pid=%d", os.Getpid())
	go func() {
		defer stopLocal()
		var pairing winproc.ShutdownPairing
		var sig os.Signal
		select {
		case sig = <-ch:
		case sig = <-cooperative:
			sig = pairing.CooperativeFirst(sig, ch)
		}
		shutdownDebugf("launcher received signal=%s launcher_pid=%d", sig.String(), os.Getpid())
		shutdownDone := make(chan int, 1)
		go func() {
			shutdownDone <- s.shutdown("signal " + sig.String())
		}()
		for {
			select {
			case nextSig := <-ch:
				shutdownDebugf("launcher received signal during shutdown=%s launcher_pid=%d", nextSig.String(), os.Getpid())
				if !pairing.Forces(nextSig) {
					// Same Ctrl+C as the cooperative request that started shutdown.
					continue
				}
				forceStart := time.Now()
				launcherInfof("forced shutdown after second signal (signal=%s)", nextSig.String())
				results := s.forceKillAll("second signal " + nextSig.String())
				logForcedShutdownComplete(time.Since(forceStart), results)
				signal.Stop(ch)
				launcherExit(1)
				return
			case exitCode := <-shutdownDone:
				signal.Stop(ch)
				launcherExit(exitCode)
				return
			}
		}
	}()
}

func startProcess(command string, args []string, cwd string, env []string, quiet bool, label string, supervisor *processSupervisor) (*managedProcess, func(), error) {
	cmd := exec.Command(command, args...)
	cmd.Dir = cwd
	cmd.Env = env
	cmd.Stdin = nil
	gracefulPIDFile := processEnvValue(env, backendPIDFileEnv)
	configureManagedProcess(cmd)
	stdout := newLimitedBuffer(capturedOutputLimit)
	var stdoutSink io.Writer
	if !quiet {
		stdoutSink = os.Stdout
	}
	cmd.Stdout = newProcessOutput(stdout, stdoutSink, os.Stderr, label+".stdout")
	cmd.Stderr = newProcessOutput(nil, os.Stderr, nil, label+".stderr")
	supervisor.mu.Lock()
	if supervisor.stopping {
		supervisor.mu.Unlock()
		return nil, nil, errSupervisorShuttingDown
	}
	if gracefulPIDFile != "" {
		if err := os.Remove(gracefulPIDFile); err != nil && !errors.Is(err, os.ErrNotExist) {
			supervisor.mu.Unlock()
			return nil, nil, fmt.Errorf("remove backend pid file: %w", err)
		}
	}
	wait, processTree, err := startManagedCommand(cmd, label)
	if err != nil {
		supervisor.mu.Unlock()
		return nil, nil, err
	}
	proc := &managedProcess{
		label:           label,
		cmd:             cmd,
		processTree:     processTree,
		gracefulPIDFile: gracefulPIDFile,
		done:            make(chan struct{}),
	}
	supervisor.children = append(supervisor.children, proc)
	childCount := len(supervisor.children)
	supervisor.mu.Unlock()
	shutdownDebugf("managed process started label=%q pid=%d command=%q args=%q cwd=%q", label, cmd.Process.Pid, command, args, cwd)
	shutdownDebugf("supervisor add child pid=%d total_children=%d", proc.cmd.Process.Pid, childCount)
	go func() {
		err := wait()
		code := 0
		if err != nil {
			code = 1
			if exitErr, ok := err.(*exec.ExitError); ok {
				code = exitErr.ExitCode()
			}
		}
		state := ""
		if cmd.ProcessState != nil {
			state = cmd.ProcessState.String()
		}
		shutdownDebugf("managed process wait complete label=%q pid=%d code=%d state=%q err=%v", label, cmd.Process.Pid, code, state, err)
		proc.mu.Lock()
		proc.exitCode = code
		proc.exited = true
		proc.mu.Unlock()
		close(proc.done)
		if label != "" && code != 0 {
			fmt.Fprintf(os.Stderr, "[kandev] %s exited (code=%d)\n", label, code)
		}
	}()
	return proc, func() {
		snapshot := stdout.Bytes()
		if len(snapshot) == 0 {
			return
		}
		fmt.Fprintln(os.Stderr, "[kandev] --- backend stdout (last captured output) ---")
		_, _ = os.Stderr.Write(snapshot)
		fmt.Fprintln(os.Stderr, "[kandev] --- end backend stdout ---")
	}, nil
}

type limitedBuffer struct {
	mu    sync.Mutex
	limit int
	buf   []byte
}

type processOutput struct {
	mu           sync.Mutex
	buffer       *limitedBuffer
	sink         io.Writer
	fallbackSink io.Writer
	label        string
	sinkDisabled bool
}

func newProcessOutput(buffer *limitedBuffer, sink io.Writer, fallbackSink io.Writer, label string) *processOutput {
	return &processOutput{buffer: buffer, sink: sink, fallbackSink: fallbackSink, label: label}
}

func (w *processOutput) Write(p []byte) (int, error) {
	if w.buffer != nil {
		_, _ = w.buffer.Write(p)
	}

	w.mu.Lock()
	defer w.mu.Unlock()
	if w.sink == nil || w.sinkDisabled {
		return len(p), nil
	}
	if _, err := w.sink.Write(p); err != nil {
		if w.fallbackSink != nil && w.fallbackSink != w.sink {
			shutdownDebugf("switching broken output sink to fallback label=%q err=%v", w.label, err)
			w.sink = w.fallbackSink
			w.fallbackSink = nil
			var fallbackErr error
			if _, fallbackErr = w.sink.Write(p); fallbackErr == nil {
				return len(p), nil
			}
			err = fallbackErr
		}
		w.sinkDisabled = true
		shutdownDebugf("disabling broken output sink label=%q err=%v", w.label, err)
		launcherInfof("warning: disabling %s output sink after write failure: %v", w.label, err)
	}
	return len(p), nil
}

func newLimitedBuffer(limit int) *limitedBuffer {
	return &limitedBuffer{limit: limit}
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.buf = append(b.buf, p...)
	if len(b.buf) > b.limit {
		b.buf = append([]byte(nil), b.buf[len(b.buf)-b.limit:]...)
	}
	return len(p), nil
}

func (b *limitedBuffer) Bytes() []byte {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]byte(nil), b.buf...)
}

func (p *managedProcess) Exited() (bool, int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.exited, p.exitCode
}

func (p *managedProcess) kill() managedProcessShutdownResult {
	start := time.Now()
	result := managedProcessShutdownResult{label: p.label}
	if p.cmd.Process == nil {
		shutdownDebugf("managed process kill skipped: process nil")
		result.err = fmt.Errorf("process is nil")
		return result
	}
	pid := p.cmd.Process.Pid
	result.pid = pid
	select {
	case <-p.done:
		shutdownDebugf("managed process kill skipped; already exited label=%q pid=%d", p.label, pid)
		return p.finishGracefulShutdown(start, pid, result)
	default:
	}
	targetPID, targetReady := p.gracefulTargetPID(pid)
	scope := managedProcessGracefulScope(targetReady)
	shutdownDebugf("managed process kill begin label=%q pid=%d grace=%s", p.label, pid, managedProcessShutdownGrace)
	shutdownDebugf("managed process graceful termination requested label=%q scope=%s root_pid=%d target_pid=%d",
		p.label, scope, pid, targetPID)
	if err := terminateManagedProcess(pid, targetPID, targetReady); err != nil {
		return p.handleGracefulTerminationError(start, result, pid, targetPID, scope, err)
	}
	shutdownDebugf("managed process graceful termination sent label=%q scope=%s root_pid=%d target_pid=%d",
		p.label, scope, pid, targetPID)
	select {
	case <-p.done:
		shutdownDebugf("managed process exited within grace pid=%d", pid)
		return p.finishGracefulShutdown(start, pid, result)
	case <-time.After(managedProcessShutdownGrace):
	}
	shutdownDebugf("managed process grace expired; sending SIGKILL pid=%d", pid)
	forced, err := p.terminateProcessTree(pid)
	result.forceKilled = forced
	if err != nil {
		if errors.Is(err, syscall.ESRCH) {
			result.forceKilled = false
			result.graceful = true
			result.duration = time.Since(start)
			shutdownDebugf("managed process group already gone before SIGKILL label=%q pid=%d", p.label, pid)
			return result
		}
		shutdownDebugf("managed process tree SIGKILL failed pid=%d err=%v; killing process", pid, err)
		shutdownDebugf("managed process SIGKILL requested label=%q pid=%d reason=%q", p.label, pid, "process_group_kill_failed")
		_ = p.cmd.Process.Kill()
		result.err = err
	}
	if waitForManagedProcessKillDone(p.done, managedProcessForceKillWait) {
		shutdownDebugf("managed process killed after grace pid=%d", pid)
	} else {
		result.err = errors.Join(result.err, fmt.Errorf("timed out waiting for process %d after SIGKILL", pid))
		shutdownDebugf("managed process kill wait timed out after SIGKILL pid=%d", pid)
	}
	result.duration = time.Since(start)
	return result
}

func (p *managedProcess) handleGracefulTerminationError(start time.Time, result managedProcessShutdownResult, pid, targetPID int, scope gracefulSignalScope, err error) managedProcessShutdownResult {
	if errors.Is(err, syscall.ESRCH) {
		shutdownDebugf("managed process graceful target already gone label=%q scope=%s root_pid=%d target_pid=%d",
			p.label, scope, pid, targetPID)
		return p.finishGracefulShutdown(start, pid, result)
	}
	shutdownDebugf("managed process graceful termination failed label=%q scope=%s root_pid=%d target_pid=%d err=%v; killing process",
		p.label, scope, pid, targetPID, err)
	shutdownDebugf("managed process SIGKILL requested label=%q pid=%d reason=%q", p.label, pid, "sigterm_failed")
	result.err = err
	result.forceKilled, err = p.terminateProcessTree(pid)
	if err != nil {
		_ = p.cmd.Process.Kill()
		result.err = errors.Join(result.err, err)
	}
	if waitForManagedProcessKillDone(p.done, managedProcessForceKillWait) {
		shutdownDebugf("managed process killed after SIGTERM failure pid=%d", pid)
	} else {
		result.err = errors.Join(result.err, fmt.Errorf("timed out waiting for process %d after SIGKILL", pid))
		shutdownDebugf("managed process kill wait timed out after SIGTERM failure pid=%d", pid)
	}
	result.duration = time.Since(start)
	return result
}

func (p *managedProcess) gracefulTargetPID(rootPID int) (int, bool) {
	if p.gracefulPIDFile == "" {
		return rootPID, true
	}
	raw, err := os.ReadFile(p.gracefulPIDFile)
	if err != nil {
		shutdownDebugf("managed process graceful target unavailable path=%q err=%v; using tree-wide fallback",
			p.gracefulPIDFile, err)
		return rootPID, false
	}
	targetPID, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil || targetPID <= 0 || !isManagedProcessTarget(rootPID, targetPID) {
		shutdownDebugf("managed process graceful target invalid path=%q value=%q; using tree-wide fallback",
			p.gracefulPIDFile, strings.TrimSpace(string(raw)))
		return rootPID, false
	}
	return targetPID, true
}

func (p *managedProcess) finishGracefulShutdown(start time.Time, pid int, result managedProcessShutdownResult) managedProcessShutdownResult {
	result.duration = time.Since(start)
	result = p.recordExitStatus(result)
	result.graceful = true
	if !managedProcessGroupCleanupSupported() {
		return result
	}
	forced, err := p.terminateProcessTree(pid)
	result.forceKilled = forced
	if err != nil {
		if errors.Is(err, syscall.ESRCH) {
			shutdownDebugf("managed process descendant group already gone label=%q pid=%d", p.label, pid)
			return result
		}
		result.err = err
		shutdownDebugf("managed process descendant force cleanup failed label=%q pid=%d err=%v", p.label, pid, err)
		return result
	}
	if forced {
		shutdownDebugf("managed process root exited; descendant process tree force cleanup completed label=%q pid=%d",
			p.label, pid)
	}
	return result
}

func (p *managedProcess) terminateProcessTree(pid int) (bool, error) {
	if p.processTree != nil {
		ctx, cancel := context.WithTimeout(context.Background(), managedProcessForceKillWait)
		defer cancel()
		return p.processTree.terminateAndWait(ctx)
	}
	if err := killManagedProcessGroup(pid); err != nil {
		return false, err
	}
	return true, nil
}

func (p *managedProcess) recordExitStatus(result managedProcessShutdownResult) managedProcessShutdownResult {
	result.exitStatusKnown, result.exitCode = p.Exited()
	return result
}

func (p *managedProcess) forceKill(reason string) managedProcessShutdownResult {
	start := time.Now()
	result := managedProcessShutdownResult{label: p.label}
	if p.cmd.Process == nil {
		shutdownDebugf("managed process force kill skipped: process nil")
		result.err = fmt.Errorf("process is nil")
		return result
	}
	pid := p.cmd.Process.Pid
	result.pid = pid
	select {
	case <-p.done:
		shutdownDebugf("managed process force kill skipped; already exited label=%q pid=%d reason=%q", p.label, pid, reason)
		return p.finishGracefulShutdown(start, pid, result)
	default:
	}
	shutdownDebugf("managed process tree SIGKILL requested label=%q pid=%d reason=%q", p.label, pid, reason)
	forced, err := p.terminateProcessTree(pid)
	result.forceKilled = forced
	if err != nil {
		if errors.Is(err, syscall.ESRCH) {
			result.forceKilled = false
			result.graceful = true
			result.duration = time.Since(start)
			shutdownDebugf("managed process group already gone before force kill label=%q pid=%d", p.label, pid)
			return result
		}
		shutdownDebugf("managed process tree SIGKILL failed pid=%d err=%v; killing process", pid, err)
		shutdownDebugf("managed process SIGKILL requested label=%q pid=%d reason=%q", p.label, pid, "force_kill_group_failed")
		_ = p.cmd.Process.Kill()
		result.err = err
	}
	if waitForManagedProcessKillDone(p.done, managedProcessForceKillWait) {
		result.duration = time.Since(start)
		shutdownDebugf("managed process force killed pid=%d", pid)
		return result
	}
	result.duration = time.Since(start)
	result.err = errors.Join(result.err, fmt.Errorf("timed out waiting for process %d after SIGKILL", pid))
	shutdownDebugf("managed process force kill wait timed out pid=%d", pid)
	return result
}

func waitForManagedProcessKillDone(done <-chan struct{}, timeout time.Duration) bool {
	select {
	case <-done:
		return true
	case <-time.After(timeout):
		return false
	}
}

// waitForAppExit blocks until the backend (or, in dev, any extra supervised
// child such as the Vite dev server) exits, then shuts the whole tree down.
// A failed tree shutdown overrides a successful app exit so callers cannot
// mistake forced or uncertain cleanup for a clean stop. Codes below zero mean
// the child was killed by a signal; for the extra-child path, treat those as 0
// like the TypeScript launcher's `signal ? 0 : code`.
func waitForAppExit(supervisor *processSupervisor, backend *restartableBackend, extra ...*managedProcess) int {
	if len(extra) == 0 {
		code := <-backend.exitCh
		if shutdownCode := supervisor.shutdown("backend exit"); shutdownCode != 0 {
			return shutdownCode
		}
		return code
	}
	select {
	case code := <-backend.exitCh:
		if shutdownCode := supervisor.shutdown("backend exit"); shutdownCode != 0 {
			return shutdownCode
		}
		return code
	case <-extra[0].done:
		_, code := extra[0].Exited()
		if shutdownCode := supervisor.shutdown(extra[0].label + " exit"); shutdownCode != 0 {
			return shutdownCode
		}
		if code < 0 {
			return 0
		}
		return code
	}
}

func logForcedShutdownComplete(duration time.Duration, results []managedProcessShutdownResult) {
	summary := summarizeShutdown(results)
	launcherInfof("forced shutdown complete (duration=%s, graceful=%d, force_killed=%d, failed=%d)",
		duration.Round(time.Millisecond), summary.graceful, summary.forceKilled, summary.failed)
}

func logShutdownComplete(duration time.Duration, results []managedProcessShutdownResult) {
	summary := summarizeShutdown(results)
	launcherInfof("graceful shutdown complete (duration=%s, graceful=%d, force_killed=%d, failed=%d)",
		duration.Round(time.Millisecond), summary.graceful, summary.forceKilled, summary.failed)
	for _, result := range results {
		if !result.forceKilled && result.err == nil && result.exitStatusKnown && result.exitCode == 0 {
			continue
		}
		label := result.label
		if label == "" {
			label = "process"
		}
		if result.err != nil {
			launcherInfof("shutdown detail: %s pid=%d stop failed after %s: %v",
				label, result.pid, result.duration.Round(time.Millisecond), result.err)
		}
		if result.forceKilled {
			launcherInfof("shutdown detail: %s pid=%d required SIGKILL after %s",
				label, result.pid, result.duration.Round(time.Millisecond))
		}
		if result.exitStatusKnown && result.exitCode != 0 {
			launcherInfof("shutdown detail: %s pid=%d exited with code %d", label, result.pid, result.exitCode)
		} else if !result.exitStatusKnown {
			launcherInfof("shutdown detail: %s pid=%d exit status was not confirmed", label, result.pid)
		}
	}
}

func summarizeShutdown(results []managedProcessShutdownResult) shutdownSummary {
	var summary shutdownSummary
	for _, result := range results {
		if result.forceKilled {
			summary.forceKilled++
		}
		if result.err != nil || result.exitStatusKnown && result.exitCode != 0 || result.graceful && !result.exitStatusKnown {
			summary.failed++
		}
		if result.graceful {
			summary.graceful++
		}
	}
	return summary
}

func shutdownExitCode(results []managedProcessShutdownResult) int {
	for _, result := range results {
		if !result.graceful || result.forceKilled || !result.exitStatusKnown || result.exitCode != 0 || result.err != nil {
			return 1
		}
	}
	return 0
}
