package process

import (
	"context"
	"fmt"
	"math"
	"os"
	"os/exec"
	"regexp"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/common/launchwrapper"
	"github.com/kandev/kandev/internal/common/ptyexec"
	"github.com/kandev/kandev/internal/common/ptyoutput"
	"github.com/kandev/kandev/internal/common/taskmemory"
	"go.uber.org/zap"
	"slices"
)

// Fallback terminal dimensions used when a caller supplies none, or supplies a
// value a PTY cannot represent.
const (
	defaultPTYCols = 120
	defaultPTYRows = 40
)

// ptyDimension narrows a terminal dimension to the uint16 that pty.Winsize and
// ptyexec.PtyHandle.Resize take. Out-of-range values fall back to the default
// rather than silently wrapping: InteractiveStartRequest.DefaultCols/DefaultRows
// are plain ints off the wire, so nothing upstream bounds them.
func ptyDimension(v, fallback int) uint16 {
	if v <= 0 || v > math.MaxUint16 {
		return uint16(fallback)
	}
	return uint16(v)
}

// interactiveProcess represents a running interactive PTY process.
type interactiveProcess struct {
	outputMu          sync.Mutex
	outputSubscribers map[string]*ptyoutput.Queue
	outputDone        chan struct{}
	info              InteractiveProcessInfo
	cmd               *exec.Cmd
	ptmx              ptyexec.PtyHandle // PTY handle (Unix: creack/pty, Windows: ConPTY)
	buffer            *ringBuffer

	// Turn detection
	promptPattern *regexp.Regexp
	idleTimeout   time.Duration
	idleTimer     *time.Timer
	idleTimerMu   sync.Mutex

	// Status tracking (vt10x-based TUI detection)
	statusTracker *StatusTracker
	lastState     AgentState

	// User shell flag - when true, process is excluded from session-level lookups
	// (ResizeBySession, GetPtyWriterBySession) to prevent conflicts with passthrough processes
	isUserShell bool

	// Set by Stop before a requested exit, so the exit is not reported as out of memory.
	stopRequested bool
	// Kill counter snapshot taken at start. Guarded by mu, and read only after the start.
	killsAtStart  uint64
	killsRecorded bool
	// Reason reported with the exit status. Guarded by mu.
	exitReason string

	// Deferred start - process created lazily on first resize
	// This ensures PTY is created at exact frontend dimensions
	started   bool
	startOnce sync.Once
	startCmd  []string
	startDir  string
	startEnv  map[string]string
	startReq  InteractiveStartRequest // Full request for deferred initialization

	// Direct output - when set, raw output goes here instead of event bus
	directOutput   DirectOutputWriter
	directOutputMu sync.RWMutex

	// WebSocket tracking - tracks whether a WebSocket is actively connected
	hasActiveWebSocket bool

	// Lifecycle
	stopOnce   sync.Once
	stopSignal chan struct{}
	waitDone   chan struct{} // closed when wait() returns (cmd.Wait completed)
	mu         sync.Mutex

	// firstOutputCh is closed by readOutput once any bytes arrive from the PTY —
	// a reliable proxy for "shell has rendered its prompt and is ready for input".
	// InitialCommand writes wait on this so heavy zsh/bash startup scripts don't
	// race with stdin echo (which would otherwise duplicate the command in output).
	firstOutputOnce sync.Once
	firstOutputCh   chan struct{}

	// firstIdleCh is closed the first time the idle detector fires for this
	// process — i.e. the CLI has finished its startup output and is ready for
	// input. Used by the lifecycle manager to inject initial task descriptions
	// for passthrough agents without a PromptFlag.
	firstIdleOnce sync.Once
	firstIdleCh   chan struct{}
}

// Start creates an interactive process entry and defers PTY creation until first resize.
// This ensures the PTY is created at exact frontend dimensions, preventing redraw issues.
func (r *InteractiveRunner) Start(ctx context.Context, req InteractiveStartRequest) (*InteractiveProcessInfo, error) {
	if req.SessionID == "" {
		return nil, fmt.Errorf("session_id is required")
	}
	if len(req.Command) == 0 {
		return nil, fmt.Errorf("command is required")
	}

	if !req.LaunchWrapper.IsZero() {
		if err := req.LaunchWrapper.Validate(); err != nil {
			return nil, err
		}
		req.LaunchWrapper.Argv = slices.Clone(req.LaunchWrapper.Argv)
	}
	id := uuid.New().String()
	if req.ProcessID != "" {
		id = req.ProcessID
	}
	now := time.Now().UTC()

	bufferMaxBytes := req.BufferMaxBytes
	if bufferMaxBytes <= 0 {
		bufferMaxBytes = r.bufferMaxBytes
	}

	// Compile prompt pattern if provided
	var promptPattern *regexp.Regexp
	if req.PromptPattern != "" {
		var compileErr error
		promptPattern, compileErr = regexp.Compile(req.PromptPattern)
		if compileErr != nil {
			r.logger.Warn("failed to compile prompt pattern, turn detection may not work",
				zap.String("pattern", req.PromptPattern),
				zap.Error(compileErr))
		}
	}

	var idleTimeout time.Duration
	if req.DisableTurnDetection {
		idleTimeout = 0 // No idle timer for user shell terminals
	} else {
		idleTimeout = req.IdleTimeout
		if idleTimeout <= 0 {
			idleTimeout = 5 * time.Second // Default 5 seconds
		}
	}

	// Create process struct WITHOUT spawning PTY yet
	// PTY will be created on first resize when we know the exact dimensions
	proc := &interactiveProcess{
		outputSubscribers: make(map[string]*ptyoutput.Queue),
		outputDone:        make(chan struct{}),
		info: InteractiveProcessInfo{
			ID:         id,
			SessionID:  req.SessionID,
			Command:    req.commandForLog(),
			WorkingDir: req.WorkingDir,
			Status:     types.ProcessStatusRunning,
			StartedAt:  now,
			UpdatedAt:  now,
		},
		buffer:        newRingBuffer(bufferMaxBytes),
		promptPattern: promptPattern,
		idleTimeout:   idleTimeout,
		lastState:     StateUnknown,
		isUserShell:   req.IsUserShell,
		stopSignal:    make(chan struct{}),
		waitDone:      make(chan struct{}),
		firstOutputCh: make(chan struct{}),
		firstIdleCh:   make(chan struct{}),
		// Store start parameters for deferred initialization
		started:  false,
		startCmd: req.Command,
		startDir: req.WorkingDir,
		startEnv: req.Env,
		startReq: req,
	}

	r.mu.Lock()
	r.processes[id] = proc
	r.mu.Unlock()

	// If immediate start is requested, start with default dimensions
	if req.ImmediateStart {
		if err := r.immediateStartProcess(req, proc, id); err != nil {
			return nil, err
		}
	} else {
		r.logger.Info("interactive process created (waiting for terminal dimensions)",
			zap.String("process_id", id),
			zap.String("session_id", req.SessionID),
			zap.Strings("command", req.commandForLog()),
			zap.String("working_dir", req.WorkingDir),
		)
	}

	r.publishStatus(proc)

	info := proc.snapshot(false)
	return &info, nil
}

// immediateStartProcess starts the PTY process immediately using default or provided dimensions.
func (r *InteractiveRunner) immediateStartProcess(req InteractiveStartRequest, proc *interactiveProcess, id string) error {
	cols := req.DefaultCols
	rows := req.DefaultRows

	// Prefer last known session dimensions from previous resize events.
	// This ensures restarted processes use the correct terminal size
	// instead of the 120x40 defaults.
	r.sessionWsMu.RLock()
	sessWs, exists := r.sessionWs[req.SessionID]
	r.sessionWsMu.RUnlock()
	if exists && sessWs != nil {
		sessWs.mu.RLock()
		if sessWs.lastCols > 0 && sessWs.lastRows > 0 {
			cols = int(sessWs.lastCols)
			rows = int(sessWs.lastRows)
		}
		sessWs.mu.RUnlock()
	}

	if cols <= 0 {
		cols = defaultPTYCols
	}
	if rows <= 0 {
		rows = defaultPTYRows
	}
	var startErr error
	proc.startOnce.Do(func() {
		r.logger.Info("immediate start - starting process with default dimensions",
			zap.String("process_id", id),
			zap.String("session_id", req.SessionID),
			zap.Int("cols", cols),
			zap.Int("rows", rows))
		startErr = r.startProcess(proc, cols, rows)
	})
	if startErr != nil {
		r.mu.Lock()
		delete(r.processes, id)
		r.mu.Unlock()
		return fmt.Errorf("failed to start process: %w", startErr)
	}
	r.logger.Info("interactive process started immediately",
		zap.String("process_id", id),
		zap.String("session_id", req.SessionID),
		zap.Strings("command", req.commandForLog()),
		zap.String("working_dir", req.WorkingDir),
	)
	return nil
}

// startProcess actually spawns the PTY and process. Called on first resize.
func (r *InteractiveRunner) startProcess(proc *interactiveProcess, cols, rows int) error {
	req := proc.startReq

	// Build command - use Background context so the process lives beyond the request
	// The process lifecycle is managed by Stop() and wait(), not by context cancellation
	env := launchwrapper.StripControlCredentials(mergeEnvWithStrip(proc.startEnv, req.StripEnv))
	args := proc.startCmd
	if !req.LaunchWrapper.IsZero() {
		var err error
		args, err = launchwrapper.Prepare(req.LaunchWrapper, args, launchwrapper.Context{WorkDir: proc.startDir, Env: env})
		if err != nil {
			return err
		}
	}
	cmd := exec.Command(args[0], args[1:]...)
	if proc.startDir != "" {
		cmd.Dir = proc.startDir
	}
	cmd.Env = env
	// Note: Do NOT set Setpgid when using PTY - it conflicts with terminal control
	// The PTY session handles process group management

	// Start process in PTY with exact dimensions from frontend
	// Unix: creack/pty, Windows: ConPTY
	ptmx, err := ptyexec.Start(cmd, ptyDimension(cols, defaultPTYCols), ptyDimension(rows, defaultPTYRows))
	if err != nil {
		if !req.LaunchWrapper.IsZero() {
			return launchwrapper.ErrContext
		}
		return fmt.Errorf("failed to start pty: %w", err)
	}
	// Publish the child before the start hook, which can take seconds, so a Stop in that window can still end it.
	proc.mu.Lock()
	proc.ptmx = ptmx
	proc.cmd = cmd
	proc.mu.Unlock()
	if cmd.Process != nil {
		taskmemory.PreferOOMKill(cmd.Process.Pid)
		if kills, err := taskmemory.OOMKillCount(); err == nil {
			proc.killsAtStart = kills
			proc.killsRecorded = true
		}
		r.mu.RLock()
		startHook := r.processStartHook
		r.mu.RUnlock()
		if startHook != nil {
			if err := startHook(cmd.Process.Pid); err != nil {
				r.logger.Warn("interactive process start hook failed",
					zap.String("process_id", proc.info.ID),
					zap.String("session_id", proc.info.SessionID),
					zap.Int("pid", cmd.Process.Pid),
					zap.Error(err))
			}
		}
	}

	// Create status tracker if a detector is configured
	var statusTracker *StatusTracker
	if req.StatusDetector != "" {
		detector := createStatusDetector()
		config := StatusTrackerConfig{
			Rows:            rows,
			Cols:            cols,
			CheckInterval:   req.CheckInterval,
			StabilityWindow: req.StabilityWindow,
		}
		if config.CheckInterval <= 0 {
			config.CheckInterval = 100 * time.Millisecond
		}
		// Create callback that will invoke the runner's state callback
		stateCallback := func(sessionID string, state AgentState) {
			if r.stateCallback != nil {
				r.stateCallback(sessionID, state)
			}
		}
		statusTracker = NewStatusTracker(req.SessionID, detector, stateCallback, config, r.logger)
		r.logger.Debug("status tracker created",
			zap.String("session_id", req.SessionID),
			zap.String("detector", req.StatusDetector))
	}

	proc.mu.Lock()
	proc.statusTracker = statusTracker
	proc.started = true
	proc.mu.Unlock()

	pid := 0
	if cmd.Process != nil {
		pid = cmd.Process.Pid
	}
	r.logger.Info("interactive process started at exact dimensions",
		zap.String("process_id", proc.info.ID),
		zap.String("session_id", proc.info.SessionID),
		zap.String("scope_id", req.ScopeID),
		zap.String("terminal_id", req.TerminalID),
		zap.String("label", req.Label),
		zap.Bool("is_user_shell", proc.isUserShell),
		zap.Strings("command", proc.startReq.commandForLog()),
		zap.String("working_dir", proc.startDir),
		zap.Int("parent_pid", os.Getpid()),
		zap.Int("cols", cols),
		zap.Int("rows", rows),
		zap.Int("os_pid", pid),
		zap.Bool("has_initial_command", req.InitialCommand != ""),
	)

	// Start output reading and process waiting goroutines
	go r.readOutput(proc)
	go r.wait(proc)

	// Wait for the shell to print its prompt before writing the initial command.
	// readOutput closes firstOutputCh on the first PTY read; without that gate a
	// heavy zsh/bash startup races the write and zsh ends up rendering the
	// command twice — once from PTY echo, once when it repaints with the
	// pending input. We still cap the wait so silent shells don't hang.
	if req.InitialCommand != "" {
		go func() {
			select {
			case <-proc.firstOutputCh:
			case <-time.After(2 * time.Second):
				r.logger.Warn("initial command write timed out waiting for shell prompt",
					zap.String("process_id", proc.info.ID))
			}
			// Brief settle so the prompt is fully painted before we type into it.
			time.Sleep(50 * time.Millisecond)
			proc.mu.Lock()
			pty := proc.ptmx
			proc.mu.Unlock()
			if pty != nil {
				_, err := pty.Write([]byte(req.InitialCommand + "\n"))
				if err != nil {
					r.logger.Warn("failed to write initial command to PTY",
						zap.String("process_id", proc.info.ID),
						zap.Error(err))
				} else {
					r.logger.Debug("wrote initial command to PTY",
						zap.String("process_id", proc.info.ID),
						zap.Bool("has_initial_command", req.InitialCommand != ""))
				}
			}
		}()
	}

	return nil
}

// WriteStdin writes data to the process stdin (through PTY).
func (r *InteractiveRunner) WriteStdin(processID string, data string) error {
	proc, ok := r.get(processID)
	if !ok {
		return fmt.Errorf("process not found: %s", processID)
	}

	proc.mu.Lock()
	started := proc.started
	ptyInstance := proc.ptmx
	proc.mu.Unlock()

	if !started {
		return fmt.Errorf("process not started yet - waiting for terminal dimensions")
	}

	if ptyInstance == nil {
		return fmt.Errorf("process stdin not available")
	}

	n, err := ptyInstance.Write([]byte(data))
	if err != nil {
		return fmt.Errorf("failed to write to stdin: %w", err)
	}
	if n != len(data) {
		return fmt.Errorf("incomplete PTY input write")
	}

	// Reset idle timer when user sends input
	r.resetIdleTimer(proc)

	return nil
}

// Stop terminates an interactive process.
func (r *InteractiveRunner) Stop(ctx context.Context, processID string) error {
	proc, ok := r.get(processID)
	if !ok {
		return fmt.Errorf("process not found: %s", processID)
	}

	pid := proc.osPID()
	proc.mu.Lock()
	proc.stopRequested = true
	proc.mu.Unlock()
	r.logger.Info("stopping interactive process",
		zap.String("process_id", processID),
		zap.String("session_id", proc.info.SessionID),
		zap.Bool("is_user_shell", proc.isUserShell),
		zap.String("scope_id", proc.startReq.ScopeID),
		zap.String("terminal_id", proc.startReq.TerminalID),
		zap.Strings("command", proc.startReq.commandForLog()),
		zap.String("working_dir", proc.info.WorkingDir),
		zap.Int("os_pid", pid),
		zap.Bool("started", proc.started))

	// Unblock anyone waiting on first-idle — the process is going away.
	proc.firstIdleOnce.Do(func() {
		close(proc.firstIdleCh)
	})

	// Signal output reader to exit
	proc.stopOnce.Do(func() {
		close(proc.stopSignal)
	})

	// Stop idle timer
	proc.idleTimerMu.Lock()
	if proc.idleTimer != nil {
		proc.idleTimer.Stop()
	}
	proc.idleTimerMu.Unlock()

	// Close PTY (this will cause the process to receive SIGHUP)
	if proc.startReq.OwnProcessGroup && pid > 0 {
		_ = terminateProcessGroup(pid)
	}
	proc.mu.Lock()
	if proc.ptmx != nil {
		_ = proc.ptmx.Close()
	}
	proc.mu.Unlock()

	// Terminate the process directly (PTY handles its own session management)
	proc.mu.Lock()
	cmd := proc.cmd
	proc.mu.Unlock()
	if cmd != nil && cmd.Process != nil {
		r.logger.Debug("interactive process terminate requested",
			zap.String("process_id", processID),
			zap.Int("pid", pid))
		_ = terminateProcess(cmd.Process)

		// Wait for the wait() goroutine to finish (it calls cmd.Wait).
		// If it doesn't exit in time, force-kill the process.
		select {
		case <-ctx.Done():
			r.logger.Warn("interactive process stop context canceled; killing process",
				zap.String("process_id", processID),
				zap.Int("os_pid", pid),
				zap.Error(ctx.Err()))
			r.logger.Debug("interactive process SIGKILL requested",
				zap.String("process_id", processID),
				zap.Int("pid", pid),
				zap.String("reason", "context_canceled"))
			_ = cmd.Process.Kill()
		case <-time.After(2 * time.Second):
			r.logger.Warn("interactive process stop timed out; killing process",
				zap.String("process_id", processID),
				zap.Int("os_pid", pid))
			r.logger.Debug("interactive process SIGKILL requested",
				zap.String("process_id", processID),
				zap.Int("pid", pid),
				zap.String("reason", "grace_expired"))
			_ = cmd.Process.Kill()
		case <-proc.waitDone:
			// Process exited cleanly
		}
	}

	if proc.startReq.OwnProcessGroup && pid > 0 {
		if err := r.killOwnedProcessGroup(ctx, pid); err != nil {
			return err
		}
		select {
		case <-proc.outputDone:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

// killOwnedProcessGroup treats a signal error as inconclusive: macOS returns
// EPERM while the remaining members are already exiting.
func (r *InteractiveRunner) killOwnedProcessGroup(ctx context.Context, pid int) error {
	err := r.killProcessGroup(pid)
	if err == nil || isProcessGroupMissing(err) {
		return nil
	}
	if !r.canVerifyProcessGroupExit() {
		return fmt.Errorf("interactive process group %d termination could not be verified: %w", pid, err)
	}
	waitCtx, cancel := context.WithTimeout(ctx, processGroupTerminateGrace)
	defer cancel()
	if r.waitForProcessGroupExit(waitCtx, pid) {
		return nil
	}
	return fmt.Errorf("interactive process group %d remains alive after force kill: %w", pid, err)
}

func (r *InteractiveRunner) canVerifyProcessGroupExit() bool {
	if r.processGroupExitProbeSupportedFn != nil {
		return r.processGroupExitProbeSupportedFn()
	}
	return processGroupExitProbeSupported()
}

func (r *InteractiveRunner) killProcessGroup(pid int) error {
	if r.killGroupFn != nil {
		return r.killGroupFn(pid)
	}
	return killProcessGroup(pid)
}

func (r *InteractiveRunner) waitForProcessGroupExit(ctx context.Context, pid int) bool {
	if r.waitGroupExitFn != nil {
		return r.waitGroupExitFn(ctx, pid)
	}
	return waitForProcessGroupExit(ctx, pid)
}

// Get retrieves process information by ID.
func (r *InteractiveRunner) Get(id string, includeOutput bool) (*InteractiveProcessInfo, bool) {
	proc, ok := r.get(id)
	if !ok {
		return nil, false
	}
	info := proc.snapshot(includeOutput)
	return &info, true
}

// GetBySession retrieves process information by session ID.
func (r *InteractiveRunner) GetBySession(sessionID string) (*InteractiveProcessInfo, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	for _, proc := range r.processes {
		if proc.info.SessionID == sessionID {
			info := proc.snapshot(false)
			return &info, true
		}
	}
	return nil, false
}

// isProcessAlive checks if the underlying OS process is still running.
// Uses a non-blocking check on waitDone which is closed when cmd.Wait returns.
// Must be called with proc.mu held.
func (r *InteractiveRunner) isProcessAlive(proc *interactiveProcess) bool {
	if proc.cmd == nil || proc.cmd.Process == nil {
		return false
	}
	select {
	case <-proc.waitDone:
		return false
	default:
		return true
	}
}

// IsProcessRunning checks if a process with the given ID exists and is running.
// This is used to detect if a process was killed (e.g., after backend restart).
func (r *InteractiveRunner) IsProcessRunning(processID string) bool {
	proc, ok := r.get(processID)
	if !ok {
		return false
	}

	proc.mu.Lock()
	defer proc.mu.Unlock()

	// Process must be started and alive
	return proc.started && r.isProcessAlive(proc)
}

// IsProcessReadyOrPending checks if a process exists and is either running or pending start.
// This is used by the terminal handler to allow connections to deferred-start processes
// that will start when the terminal sends dimensions.
func (r *InteractiveRunner) IsProcessReadyOrPending(processID string) bool {
	proc, ok := r.get(processID)
	if !ok {
		return false
	}

	proc.mu.Lock()
	defer proc.mu.Unlock()

	// Process exists but hasn't started yet (deferred start) - this is OK
	if !proc.started {
		return true
	}

	// Process started - check if still alive
	return r.isProcessAlive(proc)
}

// GetOSPID returns the underlying OS process ID for a started interactive
// process. Deferred-start processes return (0, true) until their first resize
// spawns the PTY child.
func (r *InteractiveRunner) GetOSPID(processID string) (int, bool) {
	proc, ok := r.get(processID)
	if !ok {
		return 0, false
	}
	return proc.osPID(), true
}

// GetBuffer returns the buffered output for a process.
func (r *InteractiveRunner) GetBuffer(processID string) ([]ProcessOutputChunk, bool) {
	proc, ok := r.get(processID)
	if !ok {
		return nil, false
	}
	return proc.buffer.snapshot(), true
}

func (r *InteractiveRunner) get(id string) (*interactiveProcess, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	proc, ok := r.processes[id]
	return proc, ok
}

// wait blocks until the process exits and then cleans up.
// Note: cmd.Wait() is intentionally blocking without a timeout. This is the correct
// behavior because:
// 1. Wait() is required to reap the process and prevent zombies
// 2. Stuck processes should be terminated via Stop() which sends SIGTERM/SIGKILL
// 3. Adding a timeout here would leave the process unreachable and create leaks
func (r *InteractiveRunner) wait(proc *interactiveProcess) {
	defer close(proc.waitDone)
	// Unblock first-idle waiters on exit so an early crash doesn't strand
	// callers (e.g. autoInjectInitialPrompt) until their context times out.
	// Callers can't distinguish "idle and ready" from "process exited" — the
	// subsequent WriteStdin returns "process not found" which is logged.
	defer proc.firstIdleOnce.Do(func() { close(proc.firstIdleCh) })

	exitCode, signalName, err := waitPtyProcess(proc.cmd)
	if proc.startReq.OwnProcessGroup && proc.osPID() > 0 {
		_ = killProcessGroup(proc.osPID())
	}
	status := types.ProcessStatusExited
	if err != nil {
		status = types.ProcessStatusFailed
	}
	killsNow, killsErr := taskmemory.OOMKillCount()
	proc.mu.Lock()
	proc.exitReason = taskMemoryExitReason(proc.stopRequested, err, proc.killsAtStart, proc.killsRecorded, killsNow, killsErr)
	proc.mu.Unlock()

	r.logger.Info("interactive process exited",
		zap.String("process_id", proc.info.ID),
		zap.String("session_id", proc.info.SessionID),
		zap.String("scope_id", proc.startReq.ScopeID),
		zap.String("terminal_id", proc.startReq.TerminalID),
		zap.Bool("is_user_shell", proc.isUserShell),
		zap.Strings("command", proc.startReq.commandForLog()),
		zap.String("working_dir", proc.info.WorkingDir),
		zap.Int("os_pid", proc.osPID()),
		zap.String("status", string(status)),
		zap.Int("exit_code", exitCode),
		zap.String("signal", signalName),
		zap.Error(err),
	)

	r.logInteractiveExitOutput(status, proc, exitCode)

	// Stop idle timer
	proc.idleTimerMu.Lock()
	if proc.idleTimer != nil {
		proc.idleTimer.Stop()
	}
	proc.idleTimerMu.Unlock()

	// Update process info
	proc.mu.Lock()
	proc.info.Status = status
	proc.info.ExitCode = &exitCode
	proc.info.UpdatedAt = time.Now().UTC()
	proc.mu.Unlock()

	// Close PTY
	proc.mu.Lock()
	if proc.ptmx != nil {
		_ = proc.ptmx.Close()
		proc.ptmx = nil
	}
	proc.mu.Unlock()

	r.publishStatus(proc)

	// Remove from tracking
	r.mu.Lock()
	delete(r.processes, proc.info.ID)
	r.mu.Unlock()
}

func (r *InteractiveRunner) publishOutput(proc *interactiveProcess, chunk ProcessOutputChunk) {
	// No gating needed - process starts at exact frontend dimensions via lazy start
	proc.mu.Lock()
	info := proc.info
	proc.mu.Unlock()

	output := &types.ProcessOutput{
		SessionID: info.SessionID,
		ProcessID: info.ID,
		Kind:      types.ProcessKindAgentPassthrough,
		Stream:    chunk.Stream,
		Data:      chunk.Data,
		Timestamp: chunk.Timestamp,
	}

	// Use WorkspaceTracker if available, otherwise use callback
	if r.workspaceTracker != nil {
		r.workspaceTracker.notifyWorkspaceStreamProcessOutput(output)
	} else if r.outputCallback != nil {
		r.outputCallback(output)
	}
}

func (r *InteractiveRunner) logInteractiveExitOutput(status types.ProcessStatus, proc *interactiveProcess, exitCode int) {
	if status != types.ProcessStatusFailed || proc.buffer == nil || proc.startReq.OwnProcessGroup {
		return
	}
	chunks := proc.buffer.snapshot()
	if len(chunks) == 0 {
		return
	}
	var combinedOutput string
	for _, chunk := range chunks {
		combinedOutput += chunk.Data
	}
	if len(combinedOutput) > 2000 {
		combinedOutput = combinedOutput[:2000] + "...(truncated)"
	}
	lifetime := time.Since(proc.info.StartedAt)
	fields := []zap.Field{
		zap.String("process_id", proc.info.ID), zap.String("session_id", proc.info.SessionID),
		zap.Int("exit_code", exitCode), zap.Duration("lifetime", lifetime), zap.String("output", combinedOutput),
	}
	if lifetime < 5*time.Second {
		r.logger.Error("interactive process exited early — likely startup failure", fields...)
	} else {
		r.logger.Debug("interactive process output before exit", fields...)
	}
}

func (r *InteractiveRunner) publishStatus(proc *interactiveProcess) {
	proc.mu.Lock()
	info := proc.info
	reason := proc.exitReason
	proc.mu.Unlock()

	// Convert []string command to single string for status update
	cmdStr := ""
	if len(info.Command) > 0 {
		cmdStr = info.Command[0]
	}

	update := &types.ProcessStatusUpdate{
		SessionID:  info.SessionID,
		ProcessID:  info.ID,
		Kind:       types.ProcessKindAgentPassthrough,
		Command:    cmdStr,
		WorkingDir: info.WorkingDir,
		Status:     info.Status,
		ExitCode:   info.ExitCode,
		Reason:     reason,
		Timestamp:  time.Now().UTC(),
	}

	// Use WorkspaceTracker if available, otherwise use callback
	if r.workspaceTracker != nil {
		r.workspaceTracker.notifyWorkspaceStreamProcessStatus(update)
	} else if r.statusCallback != nil {
		r.statusCallback(update)
	}
}

func (p *interactiveProcess) snapshot(includeOutput bool) InteractiveProcessInfo {
	p.mu.Lock()
	defer p.mu.Unlock()
	info := p.info
	info.OSPID = p.osPIDLocked()
	if includeOutput && p.buffer != nil {
		info.Output = p.buffer.snapshot()
	}
	return info
}

func (p *interactiveProcess) osPID() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.osPIDLocked()
}

func (p *interactiveProcess) osPIDLocked() int {
	if p.cmd == nil || p.cmd.Process == nil {
		return 0
	}
	return p.cmd.Process.Pid
}

// taskMemoryExitReason reports out-of-memory when the kernel killed a process
// that was not stopped on request, and the pool's kill counter rose while it ran.
func taskMemoryExitReason(stopRequested bool, exitErr error, killsAtStart uint64, recorded bool, killsNow uint64, countErr error) string {
	if stopRequested || !recorded || countErr != nil || !processExitedByKillSignal(exitErr) {
		return ""
	}
	if killsNow > killsAtStart {
		return types.ProcessStatusReasonOutOfMemory
	}
	return ""
}
