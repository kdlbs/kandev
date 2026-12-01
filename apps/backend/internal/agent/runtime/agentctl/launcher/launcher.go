// Package launcher provides functionality to spawn and manage agentctl as a subprocess.
// This is used in standalone mode when kandev wants to manage the agentctl lifecycle
// rather than requiring the user to start it separately.
package launcher

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	agentctlclient "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	commonconfig "github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/common/netprobe"
	"github.com/kandev/kandev/internal/common/processidentity"
	"go.uber.org/zap"
)

// Launcher manages an agentctl subprocess.
type Launcher struct {
	binaryPath       string
	host             string
	port             int
	logger           *logger.Logger
	onUnexpectedExit func()
	onRuntimeExit    func(ExitReport)
	startupConfig    commonconfig.AgentctlStartupConfig

	cmd              *exec.Cmd
	exited           chan struct{}
	mu               sync.Mutex
	childLifecycleMu sync.Mutex //nolint:unused // referenced by lifecycle_windows.go
	processIdentity  processidentity.Identity
	outputWG         sync.WaitGroup
	diagnosticMu     sync.Mutex
	diagnosticTail   string

	// For clean shutdown
	stopping bool

	// Parent liveness pipe: write-end kept open by the launcher.
	// When the backend dies (even SIGKILL), the kernel closes this FD,
	// breaking the pipe. agentctl detects the break and self-terminates.
	parentPipe *os.File

	// jobHandle holds a platform-specific kernel object used to enforce
	// "kill the child if the parent dies" without relying on the agentctl
	// process noticing on its own. On Windows it stores a Job Object handle
	// (see lifecycle_windows.go) and is accessed atomically. Unused on Unix
	// — there, the inherited pipe in launcher_pipe_unix.go covers the same
	// role; we keep the field on the shared struct so platform-specific
	// install/release methods (lifecycle_{unix,windows}.go) compile against
	// the same Launcher type.
	jobHandle uintptr //nolint:unused // referenced from lifecycle_windows.go

	// authToken is retrieved via handshake after agentctl starts.
	// agentctl generates its own token; the launcher retrieves it using the bootstrap nonce.
	authToken string
}

// Config holds configuration for the launcher.
type Config struct {
	BinaryPath       string // Path to agentctl binary (auto-detected if empty)
	Host             string // Host to bind to (default: localhost)
	Port             int    // Control port (default: 39429)
	OnUnexpectedExit func() // Called once when the child exits without Stop.
	OnRuntimeExit    func(ExitReport)
	StartupConfig    commonconfig.AgentctlStartupConfig
}

// ExitReport carries the evidence collected after a launched control process
// exits. Containment is false when its owned process tree could not be proved
// and stopped safely.
type ExitReport struct {
	PID        int
	ExitCode   int
	Identity   processidentity.Identity
	Contained  bool
	ContainErr error
	Diagnostic string
}

// New creates a new Launcher.
func New(cfg Config, log *logger.Logger) *Launcher {
	if cfg.Host == "" {
		cfg.Host = "localhost"
	}
	if cfg.Port == 0 {
		cfg.Port = 39429
	}
	if cfg.BinaryPath == "" {
		cfg.BinaryPath = findAgentctlBinary()
	}

	return &Launcher{
		binaryPath:       cfg.BinaryPath,
		host:             cfg.Host,
		port:             cfg.Port,
		onUnexpectedExit: cfg.OnUnexpectedExit,
		onRuntimeExit:    cfg.OnRuntimeExit,
		startupConfig:    cfg.StartupConfig,
		logger:           log.WithFields(zap.String("component", "agentctl-launcher")),
		exited:           make(chan struct{}),
	}
}

// BinaryPath returns the resolved path to the agentctl binary.
func (l *Launcher) BinaryPath() string {
	return l.binaryPath
}

// Port returns the actual port agentctl is running on.
// This may differ from the configured port if fallback port selection was used.
func (l *Launcher) Port() int {
	return l.port
}

// Pid returns the OS process id of the running agentctl control-server, or 0 if
// it has not started yet. This is the host-local liveness handle recorded in
// executors_running.local_pid for local/standalone rows (#1597 truthful executor rows).
func (l *Launcher) Pid() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.cmd == nil || l.cmd.Process == nil {
		return 0
	}
	return l.cmd.Process.Pid
}

// ProcessIdentity returns the verified OS identity captured immediately
// after the managed child starts. Empty identity fields never authorize a kill.
func (l *Launcher) ProcessIdentity() processidentity.Identity {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.processIdentity
}

// AuthToken returns the auth token retrieved via handshake.
// Used by the backend to authenticate requests to agentctl.
func (l *Launcher) AuthToken() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.authToken
}

// generateNonce creates a cryptographically random 32-byte hex-encoded nonce.
func generateNonce() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("failed to generate bootstrap nonce: %w", err)
	}
	return hex.EncodeToString(b), nil
}

// agentctlBinaryName returns the platform-appropriate binary name.
func agentctlBinaryName() string {
	if runtime.GOOS == "windows" {
		return "agentctl.exe"
	}
	return "agentctl"
}

// FindAgentctlBinary resolves the local agentctl binary path using the same
// search order New uses for an unspecified BinaryPath. Exported so a caller
// that adopts an already-running control server -- and therefore never
// calls New -- can still resolve the local binary artifact for callers that
// need it (e.g. uploading it into a remote/container executor), independent
// of whether this launch adopted or spawned.
func FindAgentctlBinary() string {
	return findAgentctlBinary()
}

// findAgentctlBinary attempts to locate the agentctl binary.
func findAgentctlBinary() string {
	name := agentctlBinaryName()

	// 1. Check same directory as current executable
	if exe, err := os.Executable(); err == nil {
		candidate := filepath.Join(filepath.Dir(exe), name)
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}

	// 2. Check PATH
	if path, err := exec.LookPath(name); err == nil {
		return path
	}

	// 3. Check common development locations
	candidates := []string{
		filepath.Join(".", "bin", name),
		filepath.Join(".", name),
		filepath.Join("..", name),
	}
	for _, candidate := range candidates {
		if _, err := os.Stat(candidate); err == nil {
			if abs, err := filepath.Abs(candidate); err == nil {
				return abs
			}
			return candidate
		}
	}

	return name // Fall back to PATH lookup at runtime
}

// Start spawns the agentctl subprocess and waits for it to become healthy.
func (l *Launcher) Start(ctx context.Context) error {
	l.mu.Lock()
	if l.cmd != nil {
		l.mu.Unlock()
		return fmt.Errorf("agentctl already running")
	}

	if err := l.ensurePortAvailable(); err != nil {
		l.mu.Unlock()
		return fmt.Errorf("port %d not available: %w", l.port, err)
	}

	nonce, err := generateNonce()
	if err != nil {
		l.mu.Unlock()
		return err
	}

	if err := l.buildAndStartProcess(nonce); err != nil {
		l.mu.Unlock()
		return err
	}
	// Release the lock before blocking so monitorExit() can close l.exited,
	// enabling the fast-fail path in waitForHealthy if agentctl crashes.
	l.mu.Unlock()

	if err := l.waitForHealthy(ctx); err != nil {
		l.forceKill(l.cmd.Process.Pid)
		l.closeParentPipe()
		l.releaseChildLifecycle()
		return fmt.Errorf("agentctl failed to become healthy: %w", err)
	}

	token, err := l.performHandshake(ctx, nonce)
	if err != nil {
		return err
	}

	l.mu.Lock()
	l.authToken = token
	l.mu.Unlock()

	l.logger.Info("agentctl is healthy and authenticated")
	return nil
}

// buildAndStartProcess sets up and launches the agentctl subprocess.
func (l *Launcher) buildAndStartProcess(nonce string) error {
	l.logger.Info("starting agentctl subprocess",
		zap.String("binary", l.binaryPath),
		zap.Int("port", l.port),
		zap.String("host", l.host))

	// Use exec.Command (not CommandContext) so we control shutdown via Stop().
	// CommandContext sends SIGKILL on cancellation, preventing graceful shutdown.
	l.cmd = exec.Command(l.binaryPath, fmt.Sprintf("-port=%d", l.port))

	// Inject the launcher-owned child contract. Remove inherited copies first so
	// a managed child cannot observe a conflicting host value.
	overrides, err := l.childEnvOverrides(nonce)
	if err != nil {
		return err
	}
	jobName := newWindowsJobName(runtime.GOOS)
	l.cmd.Env = withWindowsJobName(environmentWithOverrides(os.Environ(), overrides...), jobName)
	l.cmd.SysProcAttr = buildSysProcAttr(l.startupConfig.AgentSurvivalEnabled)

	// Kill-path #1 (design 01's kill-paths list, "parent-liveness pipe"):
	// skipped entirely when the capability is engaged for this launch, for
	// the same AC-EXECUTORS-SURVIVAL-001.2 reason buildSysProcAttr above
	// omits Pdeathsig -- both fire on any parent death, including SIGKILL,
	// independent of anything Stop() does.
	var pipeWrite *os.File
	if l.startupConfig.AgentSurvivalEnabled {
		clearInheritedLivenessPipeEnv(l.cmd)
	} else {
		pipeWrite, err = setupLivenessPipe(l.cmd)
		if err != nil {
			return err
		}
	}

	stdout, err := l.cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("failed to create stdout pipe: %w", err)
	}
	stderr, err := l.cmd.StderrPipe()
	if err != nil {
		return fmt.Errorf("failed to create stderr pipe: %w", err)
	}

	if err := l.cmd.Start(); err != nil {
		closePipeOnStartFailure(pipeWrite, l.cmd)
		return fmt.Errorf("failed to start agentctl: %w", err)
	}
	identity, identityErr := startedProcessIdentity(l.cmd.Process.Pid, jobName)
	l.processIdentity = identity
	if identityErr != nil {
		l.logger.Warn("could not capture agentctl process identity; descendant cleanup will fail closed",
			zap.Int("pid", l.cmd.Process.Pid), zap.Error(identityErr))
	}

	closeChildPipeEnd(l.cmd)
	l.parentPipe = pipeWrite

	// Bind the child to a kill-on-parent-exit kernel primitive (Job Object on
	// Windows, no-op on Unix where the inherited liveness pipe already covers
	// this). Failure is non-fatal: agentctl still works, but a parent crash
	// may leak an agentctl.exe that holds the control port (issue #892).
	if err := l.installChildLifecycle(l.cmd); err != nil {
		_ = l.cmd.Process.Kill()
		_ = l.cmd.Wait()
		l.closeParentPipeLocked()
		return fmt.Errorf("failed to establish agentctl process containment: %w", err)
	}

	l.logger.Info("agentctl process started", zap.Int("pid", l.cmd.Process.Pid))

	l.outputWG.Add(2)
	go func() {
		defer l.outputWG.Done()
		l.pipeOutput("stdout", stdout)
	}()
	go func() {
		defer l.outputWG.Done()
		l.pipeOutput("stderr", stderr)
	}()
	go l.monitorExit()

	return nil
}

// childEnvOverrides returns the environment entries the launcher owns for the
// agentctl child: the bootstrap nonce, the listen host, a relay-parseable log
// format, and the resolved startup contract. The listen host is the host the
// backend dials (l.host), so the control server and every instance server it
// supervises listen only there rather than on every interface.
func (l *Launcher) childEnvOverrides(nonce string) ([]string, error) {
	overrides := []string{
		"AGENTCTL_BOOTSTRAP_NONCE=" + nonce,
		"AGENTCTL_LISTEN_HOST=" + l.host,
		// Managed records cross the relay's JSON envelope allowlist; keep
		// that privacy boundary independent of inherited format settings.
		"AGENTCTL_LOG_FORMAT=json",
	}
	if l.startupConfig.Configured {
		encoded, err := commonconfig.EncodeAgentctlStartupConfig(l.startupConfig)
		if err != nil {
			return nil, err
		}
		overrides = append(overrides, commonconfig.InternalAgentctlStartupConfigEnv+"="+encoded)
	}
	return overrides, nil
}

// captureProcessIdentity is replaced by tests of the capture-failure path.
var captureProcessIdentity = processidentity.Capture

// newWindowsJobName returns the name of the launcher-owned Job Object for one
// Windows launch, and empty on other platforms, where no job is created.
func newWindowsJobName(goos string) string {
	if goos != "windows" {
		return ""
	}
	return processidentity.WindowsJobNamePrefix + uuid.NewString()
}

// withWindowsJobName drops any inherited job name and passes jobName to the
// child only when this launch creates a named job.
func withWindowsJobName(env []string, jobName string) []string {
	result := make([]string, 0, len(env)+1)
	for _, entry := range env {
		// Windows environment names are case-insensitive.
		if key, _, ok := strings.Cut(entry, "="); ok && strings.EqualFold(key, processidentity.WindowsJobNameEnv) {
			continue
		}
		result = append(result, entry)
	}
	if jobName != "" {
		result = append(result, processidentity.WindowsJobNameEnv+"="+jobName)
	}
	return result
}

// startedProcessIdentity records the started child's identity. When capture
// fails the record keeps no PID or birth token, so cleanup fails closed, but
// it keeps the job name so containment still installs the named job.
func startedProcessIdentity(pid int, jobName string) (processidentity.Identity, error) {
	identity, err := captureProcessIdentity(pid)
	if err != nil {
		identity = processidentity.Identity{}
	}
	identity.WindowsJobName = jobName
	return identity, err
}

func environmentWithOverrides(base []string, overrides ...string) []string {
	keys := make(map[string]struct{}, len(overrides))
	for _, entry := range overrides {
		key, _, ok := strings.Cut(entry, "=")
		if ok && key != "" {
			keys[key] = struct{}{}
		}
	}
	result := make([]string, 0, len(base)+len(overrides))
	for _, entry := range base {
		key, _, ok := strings.Cut(entry, "=")
		if ok {
			if _, overridden := keys[key]; overridden {
				continue
			}
		}
		result = append(result, entry)
	}
	return append(result, overrides...)
}

// performHandshake retrieves agentctl's self-generated auth token using the nonce.
// On failure it kills the process and closes the liveness pipe.
func (l *Launcher) performHandshake(ctx context.Context, nonce string) (string, error) {
	ctl := agentctlclient.NewControlClient(l.host, l.port, l.logger)
	token, err := ctl.Handshake(ctx, nonce)
	if err != nil {
		l.forceKill(l.cmd.Process.Pid)
		l.closeParentPipe()
		l.releaseChildLifecycle()
		return "", fmt.Errorf("agentctl handshake failed: %w", err)
	}
	return token, nil
}

// Stop gracefully shuts down the agentctl subprocess. Kill-path #5 (design
// 01's kill-paths list, "registered cleanup"): when the agent-survival
// capability is engaged for this launch, Stop is the sole thing the
// backend's registered shutdown cleanup calls (see provider.go), and
// AC-EXECUTORS-SURVIVAL-001.1 requires that a graceful backend shutdown
// "shall not issue a stop" to the control server or its instances -- so
// Stop becomes a no-op rather than closing the (already-unarmed) pipe and
// sending SIGTERM.
func (l *Launcher) Stop(ctx context.Context) error {
	if l.startupConfig.AgentSurvivalEnabled {
		l.logger.Info("agent-survival capability engaged; leaving agentctl running instead of stopping it")
		return nil
	}

	l.mu.Lock()

	if l.cmd == nil || l.cmd.Process == nil {
		l.mu.Unlock()
		return nil
	}

	// Check if already exited
	select {
	case <-l.exited:
		l.mu.Unlock()
		l.logger.Info("agentctl already stopped")
		l.closeStopResources()
		return nil
	default:
	}

	l.stopping = true
	pid := l.cmd.Process.Pid
	l.mu.Unlock()

	l.logger.Info("stopping agentctl subprocess", zap.Int("pid", pid))
	l.logger.Debug("agentctl subprocess stop requested", zap.Int("pid", pid))

	// Send the graceful stop signal (SIGTERM on Unix, interrupt on Windows)
	// while the parent-liveness writer stays open. Closing the writer first
	// would look like an abrupt parent loss to the child and produce a false
	// parent-death warning even though this is a planned stop.
	if err := l.gracefulStop(pid); err != nil {
		l.closeStopResources()
		return err
	}

	// Wait for process to exit or context timeout
	select {
	case <-l.exited:
		l.logger.Info("agentctl stopped gracefully")
		l.closeStopResources()
		return nil
	case <-ctx.Done():
		l.logger.Warn("graceful shutdown timed out, force killing")
		l.forceKill(pid)
		// Wait a bit for the kill to take effect
		select {
		case <-l.exited:
			l.closeStopResources()
			return nil
		case <-time.After(1 * time.Second):
			l.closeStopResources()
			return fmt.Errorf("agentctl did not exit after force kill")
		}
	}
}

// closeStopResources releases the owned liveness writer and process
// containment handle on every Stop return path.
func (l *Launcher) closeStopResources() {
	l.closeParentPipe()
	l.releaseChildLifecycle()
}

// closeParentPipe closes and nils the parent liveness pipe if open.
// Safe for concurrent use.
func (l *Launcher) closeParentPipe() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.closeParentPipeLocked()
}

// closeParentPipeLocked is like closeParentPipe but assumes mu is already held.
func (l *Launcher) closeParentPipeLocked() {
	if l.parentPipe != nil {
		_ = l.parentPipe.Close()
		l.parentPipe = nil
	}
}

// checkPortAvailable reports whether the given port is free on the effective
// listener host, using bounded connect and specific-address bind probes.
//
// A bind alone is not enough. A surviving agentctl can hold the wildcard
// address, and on macOS/BSD a bind against an active wildcard listener can
// still succeed, which would report the occupied control port as free and
// send this launch to a second server on a port the record does not name.
func checkPortAvailable(host string, port int) error {
	if !netprobe.PortAvailableAtHost(host, port) {
		return fmt.Errorf("port %d is already in use", port)
	}
	return nil
}

const maxFreePortProbeAttempts = 8

// freePortProbeAddrs returns concrete addresses for bounded temporary binds.
// Wildcard listeners are expanded to specific interface addresses.
func freePortProbeAddrs(host string) ([]string, error) {
	addresses, err := netprobe.ProbeAddresses(host)
	if err != nil {
		return nil, err
	}
	probes := make([]string, 0, len(addresses))
	for _, address := range addresses {
		probes = append(probes, net.JoinHostPort(address.String(), "0"))
	}
	return probes, nil
}

// findFreePort asks the OS for a port that is free where an agentctl child
// listening on host will bind. Each probe binds only a concrete interface
// address; it never opens a temporary wildcard listener.
func findFreePort(host string) (int, error) {
	addresses, err := netprobe.ProbeAddresses(host)
	if err != nil {
		return 0, fmt.Errorf("resolve probe addresses for %q: %w", host, err)
	}
	if len(addresses) == 0 {
		return 0, fmt.Errorf("no probe addresses for %q", host)
	}

	var lastErr error
	for attempt := 0; attempt < maxFreePortProbeAttempts; attempt++ {
		first := addresses[0]
		probe, err := net.Listen(networkForProbeAddress(first), net.JoinHostPort(first.String(), "0"))
		if err != nil {
			return 0, err
		}
		port := probe.Addr().(*net.TCPAddr).Port
		_ = probe.Close()

		if !netprobe.PortAvailableAtAddresses(addresses, port) {
			lastErr = fmt.Errorf("port %d became unavailable during fallback selection", port)
			continue
		}

		reservations := make([]net.Listener, 0, len(addresses))
		available := true
		for _, address := range addresses {
			listener, err := net.Listen(networkForProbeAddress(address), net.JoinHostPort(address.String(), fmt.Sprint(port)))
			if err != nil {
				lastErr = err
				available = false
				break
			}
			reservations = append(reservations, listener)
		}
		for _, listener := range reservations {
			_ = listener.Close()
		}
		if available {
			return port, nil
		}
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("could not reserve a fallback port after %d attempts", maxFreePortProbeAttempts)
	}
	return 0, lastErr
}

func networkForProbeAddress(address netip.Addr) string {
	if address.Is4() {
		return "tcp4"
	}
	return "tcp6"
}

// ensurePortAvailable checks if the configured port is free. If not, it
// immediately falls back to an OS-assigned free port.
func (l *Launcher) ensurePortAvailable() error {
	if err := checkPortAvailable(l.host, l.port); err == nil {
		return nil
	}

	originalPort := l.port

	l.logger.Info("port already in use, selecting a free port",
		zap.Int("port", l.port))

	freePort, err := findFreePort(l.host)
	if err != nil {
		return fmt.Errorf("port %d is in use and failed to find alternative: %w", originalPort, err)
	}
	l.logger.Info("using alternative port",
		zap.Int("original_port", originalPort),
		zap.Int("new_port", freePort))
	l.port = freePort
	return nil
}

// waitForHealthy polls the health endpoint until it succeeds or times out.
func (l *Launcher) waitForHealthy(ctx context.Context) error {
	healthURL := fmt.Sprintf("http://%s:%d/health", l.host, l.port)
	client := &http.Client{Timeout: 2 * time.Second}

	// Use exponential backoff: 100ms, 200ms, 400ms, 800ms, 1s, 1s, ...
	backoff := 100 * time.Millisecond
	maxBackoff := 1 * time.Second
	deadline := time.Now().Add(30 * time.Second)

	for time.Now().Before(deadline) {
		// Check if process already exited (e.g. port bind failure)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-l.exited:
			return fmt.Errorf("agentctl exited unexpectedly during startup (check logs above for bind errors)")
		default:
		}

		resp, err := client.Get(healthURL)
		if err == nil {
			if closeErr := resp.Body.Close(); closeErr != nil {
				l.logger.Debug("failed to close health response body", zap.Error(closeErr))
			}
			if resp.StatusCode == http.StatusOK {
				return nil
			}
			l.logger.Debug("health check returned non-200",
				zap.Int("status", resp.StatusCode))
		}

		l.logger.Debug("waiting for agentctl to be healthy",
			zap.Duration("backoff", backoff),
			zap.Error(err))

		// Wait with early exit on process death
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-l.exited:
			return fmt.Errorf("agentctl exited during health check (check logs above for bind errors)")
		case <-time.After(backoff):
		}

		backoff *= 2
		if backoff > maxBackoff {
			backoff = maxBackoff
		}
	}

	return fmt.Errorf("timeout waiting for agentctl to become healthy")
}

// childLogLevel extracts a recognized level from the agentctl child's trusted
// structured log formats. It returns the uppercased level ("INFO"/"WARN"/…)
// or "" when the line does not match one of those formats.
func childLogLevel(line string) string {
	level, _ := childLogRecord(line)
	return level
}

func childLogRecord(line string) (string, string) {
	if level, sanitized, ok := childJSONLogRecord(line); ok {
		return level, sanitized
	}
	return childTextLogLevel(line), line
}

// A well-formed console record is "<ts>\t<LEVEL>\t<caller>\t<msg>", so the
// level token must be bounded by at least a following caller field. Requiring
// three segments rejects truncated lines (e.g. "<ts>\t<token>") whose second
// field is not actually a level, so they fall back to WARN.
func childTextLogLevel(line string) string {
	fields := strings.SplitN(line, "\t", 4)
	if len(fields) >= 3 {
		if level := recognizedChildLogLevel(stripANSI(fields[1])); level != "" {
			return level
		}
	}

	if level := childSlogTextLevel(line); level != "" {
		return level
	}

	// slog.Default uses the standard log package's date/time prefix followed by
	// the level and message, for example "2026/08/12 10:00:00 INFO message".
	defaultFields := strings.Fields(line)
	if len(defaultFields) < 3 {
		return ""
	}
	if _, err := time.Parse("2006/01/02 15:04:05", defaultFields[0]+" "+defaultFields[1]); err != nil {
		return ""
	}
	return recognizedChildLogLevel(stripANSI(defaultFields[2]))
}

const agentctlJSONTimestampLayout = "2006-01-02T15:04:05.000Z0700"

const (
	childJSONLevelField = iota
	childJSONTimestampField
	childJSONCallerField
	childJSONMessageField
	childJSONFlowField
)

func childJSONLogLevel(line string) string {
	level, _, _ := childJSONLogRecord(line)
	return level
}

func childJSONLogRecord(line string) (string, string, bool) {
	values, context, ok := childJSONLogEnvelope(line)
	if !ok {
		return "", "", false
	}

	declaredLevel, levelOK := childJSONString(values[childJSONLevelField])
	timestamp, timestampOK := childJSONString(values[childJSONTimestampField])
	caller, callerOK := childJSONString(values[childJSONCallerField])
	message, messageOK := childJSONString(values[childJSONMessageField])
	if !levelOK || !timestampOK || !callerOK || !messageOK || strings.TrimSpace(caller) == "" {
		return "", "", false
	}
	if !validChildJSONLogTimestamp(timestamp) {
		return "", "", false
	}
	level := recognizedChildLogLevel(declaredLevel)
	if level == "" {
		return "", "", false
	}
	record := childLogRecordFields{
		Level:     declaredLevel,
		Timestamp: timestamp,
		Caller:    caller,
		Message:   message,
		Flow:      childExecutionFlow(message, values[childJSONFlowField]),
	}
	context.apply(&record)
	encoded, err := json.Marshal(record)
	if err != nil {
		return "", "", false
	}
	return level, string(encoded), true
}

func childJSONLogEnvelope(line string) ([5]json.RawMessage, *childLogContext, bool) {
	var empty [5]json.RawMessage
	context := newChildLogContext()
	decoder := json.NewDecoder(strings.NewReader(line))
	token, err := decoder.Token()
	if err != nil {
		return empty, context, false
	}
	delimiter, ok := token.(json.Delim)
	if !ok || delimiter != '{' {
		return empty, context, false
	}

	values, ok := childJSONLogFields(decoder, context)
	if !ok {
		return empty, context, false
	}
	closing, err := decoder.Token()
	if err != nil || closing != json.Delim('}') {
		return empty, context, false
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return empty, context, false
	}
	return values, context, true
}

func childJSONLogFields(decoder *json.Decoder, context *childLogContext) ([5]json.RawMessage, bool) {
	var values [5]json.RawMessage
	var seen uint8
	for decoder.More() {
		keyToken, err := decoder.Token()
		if err != nil {
			return values, false
		}
		key, ok := keyToken.(string)
		if !ok {
			return values, false
		}
		field := childJSONLogFieldIndex(key)
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return values, false
		}
		if field < 0 {
			context.observe(key, value)
			continue
		}
		mask := uint8(1 << field)
		if seen&mask != 0 {
			if field == childJSONFlowField {
				values[field] = nil
				continue
			}
			return values, false
		}
		seen |= mask
		values[field] = value
	}
	return values, seen&0b1111 == 0b1111
}

func childJSONLogFieldIndex(key string) int {
	switch key {
	case "level":
		return childJSONLevelField
	case "timestamp":
		return childJSONTimestampField
	case "caller":
		return childJSONCallerField
	case "msg":
		return childJSONMessageField
	case "flow":
		return childJSONFlowField
	default:
		return -1
	}
}

func childExecutionFlow(message string, raw json.RawMessage) *logger.ExecutionFlow {
	if message != logger.ExecutionFlowMessage {
		return nil
	}
	return logger.ParseExecutionFlow(raw)
}

func validChildJSONLogTimestamp(timestamp string) bool {
	parsedTimestamp, err := time.Parse(agentctlJSONTimestampLayout, timestamp)
	return err == nil && parsedTimestamp.Format(agentctlJSONTimestampLayout) == timestamp
}

func childJSONString(raw json.RawMessage) (string, bool) {
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return "", false
	}
	text, ok := value.(string)
	return text, ok
}

func childSlogTextLevel(line string) string {
	fields, ok := splitSlogTextFields(line)
	if !ok || len(fields) < 3 || !strings.HasPrefix(fields[0], "time=") ||
		!strings.HasPrefix(fields[1], "level=") {
		return ""
	}
	for _, field := range fields[2:] {
		if strings.HasPrefix(field, "msg=") {
			return recognizedChildLogLevel(stripANSI(strings.TrimPrefix(fields[1], "level=")))
		}
	}
	return ""
}

func splitSlogTextFields(line string) ([]string, bool) {
	fields := make([]string, 0, 4)
	start := -1
	inQuotes := false
	escaped := false
	for i := 0; i < len(line); i++ {
		ch := line[i]
		if start < 0 {
			if ch == ' ' || ch == '\t' {
				continue
			}
			start = i
		}
		if inQuotes {
			switch {
			case escaped:
				escaped = false
			case ch == '\\':
				escaped = true
			case ch == '"':
				inQuotes = false
			}
			continue
		}
		switch ch {
		case '"':
			inQuotes = true
		case ' ', '\t':
			fields = append(fields, line[start:i])
			start = -1
		}
	}
	if inQuotes || escaped {
		return nil, false
	}
	if start >= 0 {
		fields = append(fields, line[start:])
	}
	return fields, true
}

func recognizedChildLogLevel(level string) string {
	level = strings.ToUpper(level)
	switch level {
	case "DEBUG", "INFO", "WARN", "ERROR", "FATAL", "PANIC", "DPANIC":
		return level
	default:
		return ""
	}
}

// stripANSI removes ANSI SGR escape sequences (e.g. the color codes the
// console encoder wraps the level token in) so the bare token can be matched.
func stripANSI(s string) string {
	for {
		start := strings.IndexByte(s, 0x1b)
		if start < 0 {
			return s
		}
		end := strings.IndexByte(s[start:], 'm')
		if end < 0 {
			// Unterminated escape: leave the raw ESC byte in place rather than
			// dropping the tail, so a truncated token (e.g. "INFO\x1b[34") does
			// not collapse into a valid level and instead falls back to WARN.
			return s
		}
		s = s[:start] + s[start+end+1:]
	}
}

// monitorExit waits for the process to exit and signals via the exited channel.
func (l *Launcher) monitorExit() {
	err := l.cmd.Wait()
	l.outputWG.Wait()

	l.mu.Lock()
	stopping := l.stopping
	identity := l.processIdentity
	pid := l.cmd.Process.Pid
	code := l.cmd.ProcessState.ExitCode()
	l.mu.Unlock()

	report := ExitReport{PID: pid, ExitCode: code, Identity: identity, Diagnostic: l.diagnostic()}
	if !stopping {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		report.ContainErr = l.containOwnedChildren(ctx, identity)
		cancel()
		report.Contained = report.ContainErr == nil
	}
	l.mu.Lock()
	stopping = l.stopping
	l.mu.Unlock()

	if err != nil && !stopping {
		l.logger.Error("agentctl exited unexpectedly",
			zap.Error(err),
			zap.Int("pid", pid),
			zap.Int("exit_code", code))
	} else if !stopping {
		l.logger.Info("agentctl exited",
			zap.Int("pid", pid),
			zap.Int("exit_code", code))
	}
	if !stopping && report.Diagnostic != "" {
		l.logger.Debug("agentctl exit diagnostics",
			zap.Int("pid", pid), zap.String("diagnostic", report.Diagnostic))
	}
	if !stopping {
		if report.ContainErr != nil {
			l.logger.Error("could not verify or contain agentctl descendants",
				zap.Int("pid", pid), zap.Error(report.ContainErr))
		}
		if l.onRuntimeExit != nil {
			l.onRuntimeExit(report)
		}
		if l.onUnexpectedExit != nil {
			l.onUnexpectedExit()
		}
	}

	close(l.exited)
}
