package lifecycle

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	mrand "math/rand/v2"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pkg/sftp"
	"go.uber.org/zap"
	"golang.org/x/crypto/ssh"

	"github.com/kandev/kandev/internal/agent/agents"
	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/common/sshlaunch"
	"github.com/kandev/kandev/internal/task/models"
)

const (
	sshDefaultWorkdir       = "~/.kandev"
	sshRemoteAgentctlPath   = "~/.kandev/bin/agentctl"
	sshRemoteAgentctlSha256 = "~/.kandev/bin/agentctl.sha256"
	sshAgentctlReadyTimeout = 30 * time.Second
	sshAgentctlReadyPoll    = 500 * time.Millisecond

	sshRemoteGOOSLinux   = "linux"
	sshRemoteGOOSDarwin  = "darwin"
	sshRemoteGOOSWindows = "windows"
	sshRemoteGOARCHAMD64 = "amd64"
	sshRemoteGOARCHARM64 = "arm64"
)

// SSHRemotePlatform is the normalized remote OS/arch tuple used to choose the
// agentctl helper uploaded to SSH hosts.
type SSHRemotePlatform struct {
	GOOS      string
	GOARCH    string
	UnameOS   string
	UnameArch string
}

func (p SSHRemotePlatform) String() string {
	if p.GOOS == "" || p.GOARCH == "" {
		return "unknown"
	}
	return p.GOOS + "/" + p.GOARCH
}

// SSHRemoteInfo describes the remote host detected during connection.
type SSHRemoteInfo struct {
	UnameAll   string // `uname -a`
	OS         string // `uname -s`
	Arch       string // `uname -m`
	Platform   SSHRemotePlatform
	GitVer     string // `git --version`
	AgentctlOK bool   // true if the cached agentctl matches the local sha256
}

// SSHProbeRemote is the exported entry point for the test-connection endpoint
// to run a remote probe (uname / arch / git) over an already-dialed *ssh.Client.
func SSHProbeRemote(ctx context.Context, client *ssh.Client) (*SSHRemoteInfo, error) {
	return detectRemoteInfo(ctx, client)
}

// SSHRequireSupportedRemotePlatform is the exported Linux and macOS gate that
// Remote Docker uses.
func SSHRequireSupportedRemotePlatform(platform SSHRemotePlatform) error {
	return requireSupportedRemotePlatform(platform)
}

// SSHRequireSupportedExecutorPlatform is the exported SSH executor gate.
func SSHRequireSupportedExecutorPlatform(platform SSHRemotePlatform) error {
	return requireSupportedSSHPlatform(platform)
}

// SSHCheckAgentctlCached reports whether the remote already has an agentctl
// binary whose sha256 matches the local one. Used by the test-connection
// endpoint to inform the user whether the first launch will need to upload.
//
// Errors here are non-fatal at test time — the actual upload happens on
// CreateInstance — but they still bubble up so the UI can surface "agentctl
// not yet on remote" as a status row.
func SSHCheckAgentctlCached(ctx context.Context, client *ssh.Client, resolver *AgentctlResolver, platform SSHRemotePlatform) (bool, error) {
	localSha, hasExpectedDigest, err := resolver.expectedRemoteHelperSHA256(platform)
	if err != nil {
		return false, err
	}
	if !hasExpectedDigest {
		localSha, _, _, err = localAgentctlSha256WithContext(ctx, resolver, platform, nil)
		if err != nil {
			return false, err
		}
	}
	remoteBin, err := expandRemoteHomeForPlatform(ctx, client, sshRemoteAgentctlBinaryPath(platform), platform)
	if err != nil {
		return false, err
	}
	if isWindowsRemotePlatform(platform) {
		return checkWindowsAgentctlCached(client, remoteBin, localSha)
	}
	remoteShaFile, err := expandRemoteHomeForPlatform(ctx, client, sshRemoteAgentctlSha256Path(), platform)
	if err != nil {
		return false, err
	}
	// The `|| true` falls back to empty stdout if the sidecar is missing,
	// so a successful SSH session with no file is the "not cached" path —
	// distinct from a transport-level failure which we still want to bubble
	// up so the test endpoint can show a real error instead of "needs upload".
	out, _, err := runSSHCommand(ctx, client, "cat "+shellQuote(remoteShaFile)+" 2>/dev/null || true")
	if err != nil {
		return false, fmt.Errorf("ssh: read remote agentctl sha256: %w", err)
	}
	return strings.TrimSpace(out) == localSha, nil
}

// runSSHCommand executes a single command on the remote and returns its
// stdout, stderr, and any error. It is the workhorse for platform detection,
// remote mkdir, git clone, sha256 checks, and the like.
func runSSHCommand(ctx context.Context, client *ssh.Client, cmd string) (stdout, stderr string, err error) {
	return runSSHCommandStdin(ctx, client, cmd, nil)
}

// runSSHCommandStdin is like runSSHCommand but feeds stdin to the remote
// process. Used for the auth-setup path, where secret env vars are written
// to stdin (and sourced by the wrapped shell) instead of inlined into the
// command string — that keeps them out of the remote shell's argv and out
// of `ps aux` / `/proc/PID/cmdline` for the brief window the script runs.
func runSSHCommandStdin(ctx context.Context, client *ssh.Client, cmd string, stdin io.Reader) (stdout, stderr string, err error) {
	session, err := openSSHSession(ctx, client)
	if err != nil {
		return "", "", fmt.Errorf("ssh: new session: %w", err)
	}
	defer func() { _ = session.Close() }()

	// Synchronized because the cancellation path below reads these while
	// session.Run is still going — see syncBuffer.
	var outBuf, errBuf syncBuffer
	session.Stdout = &outBuf
	session.Stderr = &errBuf
	if stdin != nil {
		session.Stdin = stdin
	}

	done := make(chan error, 1)
	go func() {
		done <- session.Run(cmd)
	}()
	select {
	case <-ctx.Done():
		_ = session.Signal(ssh.SIGTERM)
		return outBuf.String(), errBuf.String(), ctx.Err()
	case err := <-done:
		return outBuf.String(), errBuf.String(), err
	}
}

// boundedSSHOutput retains at most limit bytes of one remote stream while
// always draining the channel. Overflow is reported once through onOverflow so
// the command can be torn down instead of letting a faulty remote grow backend
// memory until the context deadline.
type boundedSSHOutput struct {
	mu         sync.Mutex
	buf        bytes.Buffer
	limit      int
	overflow   bool
	onOverflow func()
}

func newBoundedSSHOutput(limit int, onOverflow func()) *boundedSSHOutput {
	if limit < 0 {
		limit = 0
	}
	return &boundedSSHOutput{limit: limit, onOverflow: onOverflow}
}

func (b *boundedSSHOutput) Write(p []byte) (int, error) {
	b.mu.Lock()
	remaining := b.limit - b.buf.Len()
	if remaining > 0 {
		writeLen := len(p)
		if writeLen > remaining {
			writeLen = remaining
		}
		_, _ = b.buf.Write(p[:writeLen])
	}
	overflowed := len(p) > remaining
	if overflowed {
		b.overflow = true
	}
	onOverflow := b.onOverflow
	b.mu.Unlock()
	if overflowed && onOverflow != nil {
		onOverflow()
	}
	// Consume the whole chunk so the SSH channel keeps draining.
	return len(p), nil
}

func (b *boundedSSHOutput) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func (b *boundedSSHOutput) Overflowed() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.overflow
}

// runSSHCommandStdinBounded is the bounded form used for private helper
// responses. Both streams are capped while every chunk is still drained; any
// overflow tear down the session and is reported to the caller.
func runSSHCommandStdinBounded(
	ctx context.Context,
	client *ssh.Client,
	cmd string,
	stdin io.Reader,
	limit int,
) (stdout, stderr string, overflow bool, err error) {
	session, err := openSSHSession(ctx, client)
	if err != nil {
		return "", "", false, fmt.Errorf("ssh: new session: %w", err)
	}
	defer func() { _ = session.Close() }()

	var overflowOnce sync.Once
	overflowCh := make(chan struct{})
	signalOverflow := func() { overflowOnce.Do(func() { close(overflowCh) }) }
	outBuf := newBoundedSSHOutput(limit, signalOverflow)
	errBuf := newBoundedSSHOutput(limit, signalOverflow)
	session.Stdout = outBuf
	session.Stderr = errBuf
	if stdin != nil {
		session.Stdin = stdin
	}

	done := make(chan error, 1)
	go func() { done <- session.Run(cmd) }()
	select {
	case <-ctx.Done():
		_ = session.Signal(ssh.SIGTERM)
		return outBuf.String(), errBuf.String(), outBuf.Overflowed() || errBuf.Overflowed(), ctx.Err()
	case <-overflowCh:
		_ = session.Close()
		select {
		case <-done:
		case <-time.After(time.Second):
		}
		return outBuf.String(), errBuf.String(), true, nil
	case err := <-done:
		return outBuf.String(), errBuf.String(), outBuf.Overflowed() || errBuf.Overflowed(), err
	}
}

// openSSHSession makes the channel-open part of a command context-aware.
// x/crypto/ssh does not accept a context for Client.NewSession, and a remote
// transport can leave that call blocked after the caller has cancelled. Close
// the client on cancellation to release the blocked mux. A client whose
// channel open cannot complete before its context expires is no longer safe to
// reuse, so closing it is the only bounded outcome.
func openSSHSession(ctx context.Context, client *ssh.Client) (*ssh.Session, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if client == nil {
		return nil, errors.New("nil SSH client")
	}

	type result struct {
		session *ssh.Session
		err     error
	}
	opened := make(chan result, 1)
	go func() {
		session, err := client.NewSession()
		opened <- result{session: session, err: err}
	}()

	select {
	case result := <-opened:
		return result.session, result.err
	case <-ctx.Done():
		_ = client.Close()
		result := <-opened
		if result.session != nil {
			_ = result.session.Close()
		}
		return nil, ctx.Err()
	}
}

// syncBuffer is a bytes.Buffer safe for concurrent use by one writer and one
// reader. It exists for runSSHCommandStdin's cancellation path: that path
// returns while session.Run is still executing, so golang.org/x/crypto/ssh's
// stdout/stderr copier goroutines are still writing into these buffers when we
// read them — a data race on a plain bytes.Buffer, and one that outlives the
// call, since the copiers keep writing until the remote command actually ends.
//
// Deliberately not an io.ReaderFrom: bytes.Buffer implements ReadFrom, and
// io.Copy prefers it, which would let the copier reach the underlying buffer
// without taking the lock. Exposing only Write keeps every mutation guarded.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

// String returns a consistent snapshot of whatever the remote has sent so far.
func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// detectRemoteInfo runs a tiny probe to learn about the host. The support gate
// happens at the caller — this function only reports.
func detectRemoteInfo(ctx context.Context, client *ssh.Client) (*SSHRemoteInfo, error) {
	info := &SSHRemoteInfo{}
	if out, _, err := runSSHCommand(ctx, client, "uname -a"); err == nil {
		info.UnameAll = strings.TrimSpace(out)
	}
	out, _, err := runSSHCommand(ctx, client, "uname -m")
	if err != nil {
		if winInfo, ok := detectWindowsRemoteInfo(ctx, client); ok {
			return winInfo, nil
		}
		return nil, fmt.Errorf("ssh: uname -m: %w", err)
	}
	info.Arch = strings.TrimSpace(out)
	out, _, err = runSSHCommand(ctx, client, "uname -s")
	if err != nil {
		if winInfo, ok := detectWindowsRemoteInfo(ctx, client); ok {
			return winInfo, nil
		}
		return nil, fmt.Errorf("ssh: uname -s: %w", err)
	}
	info.OS = strings.TrimSpace(out)
	platform, _ := normalizeSSHRemotePlatform(info.OS, info.Arch)
	info.Platform = platform

	if out, _, err := runSSHCommand(ctx, client, "git --version"); err == nil {
		info.GitVer = strings.TrimSpace(out)
	}
	return info, nil
}

func normalizeSSHRemotePlatform(osName, arch string) (SSHRemotePlatform, bool) {
	goos := normalizeSSHRemoteOS(osName)
	goarch := normalizeSSHRemoteArch(arch)
	platform := SSHRemotePlatform{GOOS: goos, GOARCH: goarch, UnameOS: osName, UnameArch: arch}
	if err := requireSupportedSSHPlatform(platform); err != nil {
		return platform, false
	}
	return platform, true
}

func normalizeSSHRemoteOS(osName string) string {
	lower := strings.ToLower(strings.TrimSpace(osName))
	switch {
	case lower == sshRemoteGOOSLinux:
		return sshRemoteGOOSLinux
	case lower == sshRemoteGOOSDarwin:
		return sshRemoteGOOSDarwin
	case lower == sshRemoteGOOSWindows, lower == "windows_nt",
		strings.HasPrefix(lower, "mingw"),
		strings.HasPrefix(lower, "msys"),
		strings.HasPrefix(lower, "cygwin"):
		return sshRemoteGOOSWindows
	default:
		return ""
	}
}

func normalizeSSHRemoteArch(arch string) string {
	switch strings.ToLower(strings.TrimSpace(arch)) {
	case "x86_64", "amd64":
		return sshRemoteGOARCHAMD64
	case "arm64", "aarch64", "arm64v8":
		return sshRemoteGOARCHARM64
	default:
		return ""
	}
}

// requireSupportedRemotePlatform is the Linux and macOS gate shared by Remote
// Docker and plugin executors. The SSH executor uses requireSupportedSSHPlatform.
func requireSupportedRemotePlatform(platform SSHRemotePlatform) error {
	if isPOSIXRemotePlatform(platform) {
		return nil
	}
	return fmt.Errorf(
		"unsupported remote platform %q — supported platforms are linux/{amd64,arm64} and darwin/{amd64,arm64}",
		reportedRemotePlatform(platform),
	)
}

// requireSupportedSSHPlatform accepts the platforms the SSH executor can drive:
// Linux and macOS through a POSIX shell, and x64 Windows through PowerShell.
func requireSupportedSSHPlatform(platform SSHRemotePlatform) error {
	if isPOSIXRemotePlatform(platform) || platform.String() == sshRemoteGOOSWindows+"/"+sshRemoteGOARCHAMD64 {
		return nil
	}
	return fmt.Errorf(
		"unsupported remote platform %q — SSH executor supports linux/{amd64,arm64}, darwin/{amd64,arm64}, and windows/amd64",
		reportedRemotePlatform(platform),
	)
}

func isPOSIXRemotePlatform(platform SSHRemotePlatform) bool {
	switch platform.String() {
	case sshRemoteGOOSLinux + "/" + sshRemoteGOARCHAMD64,
		sshRemoteGOOSLinux + "/" + sshRemoteGOARCHARM64,
		sshRemoteGOOSDarwin + "/" + sshRemoteGOARCHARM64,
		sshRemoteGOOSDarwin + "/" + sshRemoteGOARCHAMD64:
		return true
	default:
		return false
	}
}

// reportedRemotePlatform names a platform for errors, preferring the raw uname
// values when normalization could not map them.
func reportedRemotePlatform(platform SSHRemotePlatform) string {
	reported := platform.String()
	if reported == "unknown" && (platform.UnameOS != "" || platform.UnameArch != "") {
		reported = fmt.Sprintf("%s/%s", platform.UnameOS, platform.UnameArch)
	}
	return reported
}

// expandRemoteHome rewrites a leading ~/ to the home directory reported by the
// remote (`echo $HOME`, or %USERPROFILE% on Windows). The result is an
// absolute path. Called once per connection and cached by the caller.
func expandRemoteHome(ctx context.Context, client *ssh.Client, path string) (string, error) {
	return expandRemoteHomeForPlatform(ctx, client, path, SSHRemotePlatform{})
}

func expandRemoteHomeForPlatform(ctx context.Context, client *ssh.Client, rawPath string, platform SSHRemotePlatform) (string, error) {
	if isWindowsRemotePlatform(platform) || isWindowsRemotePath(rawPath) {
		return expandWindowsRemoteHome(ctx, client, rawPath)
	}
	if !strings.HasPrefix(rawPath, "~/") && rawPath != "~" {
		return rawPath, nil
	}
	out, _, err := runSSHCommand(ctx, client, "printf %s \"$HOME\"")
	if err != nil {
		if winExpanded, winErr := expandWindowsRemoteHome(ctx, client, rawPath); winErr == nil {
			return winExpanded, nil
		}
		return "", fmt.Errorf("ssh: resolve $HOME: %w", err)
	}
	home := strings.TrimSpace(out)
	if home == "" {
		return "", errors.New("ssh: remote $HOME is empty")
	}
	if isWindowsRemotePath(home) {
		if rawPath == "~" {
			return cleanWindowsRemotePath(home), nil
		}
		return joinWindowsRemotePath(home, rawPath[2:]), nil
	}
	if rawPath == "~" {
		return home, nil
	}
	return home + "/" + rawPath[2:], nil
}

// localAgentctlSha256 returns the hex sha256 of the local agentctl binary
// resolved via AgentctlResolver. Used to decide whether to re-upload.
func localAgentctlSha256(resolver *AgentctlResolver, platform SSHRemotePlatform) (string, []byte, string, error) {
	return localAgentctlSha256WithContext(context.Background(), resolver, platform, nil)
}

func localAgentctlSha256WithContext(ctx context.Context, resolver *AgentctlResolver, platform SSHRemotePlatform, onProgress PrepareProgressCallback) (string, []byte, string, error) {
	path, err := resolver.ResolveRemoteBinaryContext(ctx, platform, onProgress)
	if err != nil {
		return "", nil, "", err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", nil, "", fmt.Errorf("read agentctl: %w", err)
	}
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:]), data, path, nil
}

// ensureAgentctlOnHost uploads the agentctl binary if the remote's cached sha256
// differs from the local binary's sha256. Returns the absolute remote path.
func ensureAgentctlOnHost(ctx context.Context, client *ssh.Client, resolver *AgentctlResolver, platform SSHRemotePlatform, log *logger.Logger) (string, error) {
	return ensureAgentctlOnHostWithProgress(ctx, ctx, client, resolver, platform, log, nil)
}

func ensureAgentctlOnHostWithProgress(ctx, helperCtx context.Context, client *ssh.Client, resolver *AgentctlResolver, platform SSHRemotePlatform, log *logger.Logger, onProgress PrepareProgressCallback) (string, error) {
	localSha, localData, localPath, err := localAgentctlSha256WithContext(helperCtx, resolver, platform, onProgress)
	if err != nil {
		return "", err
	}

	remoteBin, err := expandRemoteHomeForPlatform(ctx, client, sshRemoteAgentctlBinaryPath(platform), platform)
	if err != nil {
		return "", err
	}
	if isWindowsRemotePlatform(platform) {
		return ensureWindowsAgentctlOnHost(client, localSha, localData, localPath, remoteBin, log)
	}
	remoteShaFile, err := expandRemoteHomeForPlatform(ctx, client, sshRemoteAgentctlSha256Path(), platform)
	if err != nil {
		return "", err
	}

	// Compare existing remote sha256, if any. Every path that lands in a
	// shell-interpreted command goes through shellQuote so a remote $HOME
	// (or anything else with metacharacters) can't break the parse — even
	// though the path was supplied by the remote, not the kandev user.
	if out, _, err := runSSHCommand(ctx, client, "cat "+shellQuote(remoteShaFile)+" 2>/dev/null"); err == nil {
		if strings.TrimSpace(out) == localSha {
			// Verify the binary is also still there and executable.
			if _, _, terr := runSSHCommand(ctx, client, "test -x "+shellQuote(remoteBin)); terr == nil {
				log.Debug("agentctl already up-to-date on remote", zap.String("sha256", localSha))
				return remoteBin, nil
			}
		}
	}

	log.Info("uploading agentctl to remote",
		zap.String("local_path", localPath),
		zap.String("remote_path", remoteBin),
		zap.String("sha256", localSha),
		zap.Int("bytes", len(localData)))

	if _, _, err := runSSHCommand(ctx, client, "mkdir -p "+shellQuote(filepath.Dir(remoteBin))); err != nil {
		return "", fmt.Errorf("ssh: mkdir for agentctl: %w", err)
	}
	if err := sftpUploadBytes(client, remoteBin, localData, 0o755); err != nil {
		return "", fmt.Errorf("ssh: upload agentctl: %w", err)
	}
	if err := sftpUploadBytes(client, remoteShaFile, []byte(localSha+"\n"), 0o644); err != nil {
		return "", fmt.Errorf("ssh: upload agentctl sha256: %w", err)
	}
	// Sanity check.
	if _, _, err := runSSHCommand(ctx, client, "test -x "+shellQuote(remoteBin)); err != nil {
		return "", fmt.Errorf("ssh: agentctl not executable after upload: %w", err)
	}
	return remoteBin, nil
}

// sftpUploadBytes writes data to remotePath via SFTP with the given mode.
// Intermediate directories must already exist.
//
// The temp filename includes a random suffix so two concurrent uploaders
// targeting the same remotePath don't collide: with a shared `.tmp` name
// the second rename would error with "file does not exist" once the first
// uploader's rename consumed the temp file. Each uploader writes to its
// own temp, then races on the rename — last-writer-wins is safe because
// callers always upload identical content (sha256-keyed binary) or
// content that doesn't matter if it loses the race (the sha256 sidecar).
func sftpUploadBytes(client *ssh.Client, remotePath string, data []byte, mode os.FileMode) error {
	c, err := sftp.NewClient(client)
	if err != nil {
		return fmt.Errorf("sftp: new client: %w", err)
	}
	defer func() { _ = c.Close() }()

	tmp := fmt.Sprintf("%s.tmp.%d.%d", remotePath, os.Getpid(), mrand.Uint64())
	f, err := c.Create(tmp)
	if err != nil {
		return fmt.Errorf("sftp: create %s: %w", tmp, err)
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = c.Remove(tmp)
		return fmt.Errorf("sftp: write %s: %w", tmp, err)
	}
	if err := f.Close(); err != nil {
		_ = c.Remove(tmp)
		return fmt.Errorf("sftp: close %s: %w", tmp, err)
	}
	if err := c.Chmod(tmp, mode); err != nil {
		_ = c.Remove(tmp)
		return fmt.Errorf("sftp: chmod %s: %w", tmp, err)
	}
	if err := c.PosixRename(tmp, remotePath); err != nil {
		// Some servers don't support POSIX rename; fall back to a non-atomic rename.
		if rerr := c.Rename(tmp, remotePath); rerr != nil {
			_ = c.Remove(tmp)
			return fmt.Errorf("sftp: rename %s -> %s: %w", tmp, remotePath, rerr)
		}
	}
	return nil
}

// shellQuote is a minimal POSIX shell-safe single-quote wrapper.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// defaultLoginShell is the shell used when the profile didn't pick one
// explicitly. bash is on virtually every Linux distro (including the
// e2e Alpine image, which symlinks /bin/sh → bash via the bash package)
// and is what nvm/asdf/brew assume — so it's the right default for the
// "agent isn't on PATH" diagnosis.
const defaultLoginShell = "bash"

// SSHDefaultShellForPlatform returns the login shell Kandev should prefer
// when an SSH profile has no explicit shell saved.
func SSHDefaultShellForPlatform(platform SSHRemotePlatform) string {
	switch platform.GOOS {
	case sshRemoteGOOSDarwin:
		return "zsh"
	case sshRemoteGOOSWindows:
		return defaultWindowsLoginShell
	default:
		return defaultLoginShell
	}
}

// SSHCompatibleShell returns shell when the host platform can run it, and the
// platform default otherwise: Windows runs only PowerShell, and Linux and macOS
// run only POSIX login shells. An unknown platform keeps the saved shell.
func SSHCompatibleShell(shell string, platform SSHRemotePlatform) string {
	trimmed := strings.TrimSpace(shell)
	if trimmed == "" {
		return SSHDefaultShellForPlatform(platform)
	}
	if platform.GOOS != "" && isWindowsRemotePlatform(platform) != isPowerShellShell(trimmed) {
		return SSHDefaultShellForPlatform(platform)
	}
	return trimmed
}

// WrapLoginShell wraps cmd in a login shell so commands run under
// a login shell that has sourced the user's profile (~/.profile,
// ~/.bash_profile, etc.). This is the canonical fix for "I have nvm
// installed but kandev can't find npx" — sshd's default exec channel
// runs a non-interactive non-login shell which doesn't pick up shell-init
// PATH additions.
//
// Empty shell falls back to defaultLoginShell. The inner command is quoted for
// the configured shell grammar.
func WrapLoginShell(shell, cmd string) string {
	if shell == "" {
		shell = defaultLoginShell
	}
	quote := shellQuote(cmd)
	if !isPowerShellShell(shell) {
		quote = crossShellQuote(cmd)
	}
	return shell + " -lc " + quote
}

// crossShellQuote quotes value for POSIX shells, fish and one-line csh commands. Backslashes stay
// outside the single quotes because fish treats them as escapes inside.
func crossShellQuote(value string) string {
	escaped := strings.NewReplacer("'", `'\''`, `\`, `'\\'`).Replace(value)
	return "'" + escaped + "'"
}

// ProbeRemoteBinary runs `command -v <binary>` (or Get-Command under
// PowerShell) over the existing SSH client
// and reports whether the binary resolves on the remote's $PATH. Returns
// the resolved absolute path on success (the `command -v` stdout), or an
// empty string when missing. err is non-nil only when the SSH call itself
// fails — a missing binary is not an error.
//
// shell is the login shell to run the probe under (e.g. "bash", "zsh");
// empty defaults to bash. Running through a login shell is what makes the
// probe pick up nvm/asdf/brew PATH setup — without it, every node-based
// agent would show as "missing" on dev machines.
//
// Exported for the SSH agent-readiness probe in package ssh; callers
// outside lifecycle would otherwise have to copy the shellQuote + run
// dance and risk drifting from the launch-time pre-flight semantics.
func ProbeRemoteBinary(ctx context.Context, client *ssh.Client, shell, binary string) (string, error) {
	if isPowerShellShell(shell) {
		return probeWindowsRemoteBinary(ctx, client, shell, binary)
	}
	probe := "command -v " + shellQuote(binary) + " 2>/dev/null || true"
	out, _, err := runSSHCommand(ctx, client, WrapLoginShell(shell, probe))
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// ensureRemoteTaskDir creates <workdirRoot>/<taskDirName> if missing and
// returns the absolute remote path. Repo clones happen via the prepare-script
// path (scriptengine), not here; this is just the parent dir.
func ensureRemoteTaskDir(ctx context.Context, client *ssh.Client, workdirRoot, taskDirName string, platform SSHRemotePlatform) (string, error) {
	if taskDirName == "" {
		return "", errors.New("ssh: task dir name is empty")
	}
	if isWindowsRemotePlatform(platform) || isWindowsRemotePath(workdirRoot) {
		return ensureWindowsRemoteTaskDir(ctx, client, workdirRoot, taskDirName)
	}
	root, err := expandRemoteHome(ctx, client, workdirRoot)
	if err != nil {
		return "", err
	}
	taskDir := root + "/tasks/" + taskDirName
	if err := checkSSHTaskDirStopMarker(ctx, client, taskDir); err != nil {
		return "", err
	}
	if _, _, err := runSSHCommand(ctx, client, "mkdir -p "+shellQuote(taskDir)); err != nil {
		return "", fmt.Errorf("ssh: mkdir task dir %s: %w", taskDir, err)
	}
	return taskDir, nil
}

// ensureReuseRequiredRemoteTaskDirExists verifies the canonical task directory
// before a sibling launch creates its session-scoped runtime directory beneath
// it. Attach-only reuse must never turn a missing workspace into a replacement
// directory through the later mkdir -p for that session directory.
func ensureReuseRequiredRemoteTaskDirExists(ctx context.Context, client *ssh.Client, taskDir string) error {
	if strings.TrimSpace(taskDir) == "" {
		return fmt.Errorf("%w: missing remote task directory", models.ErrWorkspaceReuseUnsafe)
	}
	if err := checkSSHTaskDirStopMarker(ctx, client, taskDir); err != nil {
		return err
	}
	if isWindowsRemotePath(taskDir) {
		return ensureReuseRequiredWindowsRemoteTaskDirExists(ctx, client, taskDir)
	}
	if _, _, err := runSSHCommand(ctx, client, "test -d "+shellQuote(taskDir)); err != nil {
		return fmt.Errorf("%w: remote task directory is unavailable", models.ErrWorkspaceReuseUnsafe)
	}
	return nil
}

// ensureRemoteSessionDir creates <taskDir>/.kandev/sessions/<sessionID>/ and
// returns the absolute remote path. Per-session runtime data (PID file, logs,
// agentctl socket) lives here.
func ensureRemoteSessionDir(ctx context.Context, client *ssh.Client, taskDir, sessionID string) (string, error) {
	if sessionID == "" {
		return "", errors.New("ssh: session ID is empty")
	}
	if isWindowsRemotePath(taskDir) {
		return ensureWindowsRemoteSessionDir(ctx, client, taskDir, sessionID)
	}
	sessionDir := taskDir + "/.kandev/sessions/" + sessionID
	// Change into the canonical directory before creating session-scoped state.
	// A path-based mkdir -p could recreate taskDir after an attach-only probe
	// observed it, whereas cd fails if the canonical workspace disappeared.
	command := "cd -- " + shellQuote(taskDir) + " && mkdir -p -- " + shellQuote(".kandev/sessions/"+sessionID)
	if _, _, err := runSSHCommand(ctx, client, command); err != nil {
		return "", fmt.Errorf("ssh: mkdir session dir: %w", err)
	}
	return sessionDir, nil
}

// startRemoteAgentctl launches an agentctl process on the remote with a
// kandev-chosen port and waits for the agentctl log to confirm a successful
// bind. Returns the chosen port and the process PID.
//
// On-remote layout written by the launch wrapper:
//
//	<sessionDir>/agentctl.pid   — written by the wrapper script ($!)
//	<sessionDir>/agentctl.log   — agentctl's own stdout+stderr
//
// agentctl honors AGENTCTL_PORT from its environment (default 39429). We pick
// a per-session port from a wide ephemeral range and retry bind collisions on
// the remote before failing the launch.
func startRemoteAgentctl(
	ctx context.Context,
	client *ssh.Client,
	shell, agentctlBin, workspacePath, sessionDir string,
	env map[string]string,
	log *logger.Logger,
) (port int, pid int, err error) {
	if isPowerShellShell(shell) {
		return retryRemoteAgentctlPort(pickRemoteAgentctlPort, func(port int) (int, error) {
			return startRemoteWindowsAgentctlOnPort(
				ctx, client, shell, agentctlBin, workspacePath, sessionDir, env, port, log,
			)
		})
	}
	envScript, err := buildSSHEnvInitScript(env)
	if err != nil {
		return 0, 0, fmt.Errorf("ssh: launch agentctl: %w", err)
	}
	return retryRemoteAgentctlPort(pickRemoteAgentctlPort, func(port int) (int, error) {
		return startRemoteAgentctlOnPort(
			ctx, client, shell, agentctlBin, workspacePath, sessionDir, envScript, port, log,
		)
	})
}

var errSSHAgentctlPortInUse = errors.New("ssh: remote agentctl port is already in use")

const sshAgentctlPortAttempts = 5

func retryRemoteAgentctlPort(
	pickPort func() int,
	start func(port int) (pid int, err error),
) (port int, pid int, err error) {
	var lastErr error
	for range sshAgentctlPortAttempts {
		port = pickPort()
		pid, err = start(port)
		if err == nil {
			return port, pid, nil
		}
		lastErr = err
		if !errors.Is(err, errSSHAgentctlPortInUse) {
			// Preserve whatever start() reported (e.g. a live pid on a
			// ready-timeout) so the caller can still tear down a process that
			// did start, instead of leaking it.
			return port, pid, err
		}
	}
	return 0, 0, fmt.Errorf(
		"ssh: agentctl exhausted %d remote port attempts: %w",
		sshAgentctlPortAttempts,
		lastErr,
	)
}

func startRemoteAgentctlOnPort(
	ctx context.Context,
	client *ssh.Client,
	shell, agentctlBin, workspacePath, sessionDir, envScript string,
	port int,
	log *logger.Logger,
) (pid int, err error) {

	// Wrap the agentctl exec in a login shell so the spawned process
	// inherits the user's $PATH (nvm/asdf/brew etc.). Without this, even
	// if `npx` is installed via nvm, agentctl's child processes won't
	// find it because the SSH-exec channel runs a non-interactive non-
	// login shell and `nohup` inherits whatever that shell's PATH was.
	// The launch environment is supplied on stdin, never embedded in the
	// command string. That keeps transient Git credentials out of argv and
	// remote process listings while letting the long-lived agentctl inherit
	// exactly the same resolved credentials as clone/setup commands.
	innerScript := fmt.Sprintf(
		`set -ae
`+sshStdinEnvImport+`
set +a
set -e
if [ -n "${AGENTCTL_DURABLE_STATE_ROOT:-}" ]; then
  umask 077
fi
mkdir -p %[1]s
: > %[1]s/agentctl.log
AGENTCTL_PORT=%[4]d nohup %[2]s --workdir %[3]s \
  >> %[1]s/agentctl.log 2>&1 < /dev/null &
AGENTCTL_PID=$!
disown "$AGENTCTL_PID" 2>/dev/null || true
echo "$AGENTCTL_PID" > %[1]s/agentctl.pid
echo "$AGENTCTL_PID"
`,
		shellQuote(sessionDir),
		shellQuote(agentctlBin),
		shellQuote(workspacePath),
		port,
	)
	out, stderr, err := runSSHCommandStdin(ctx, client, WrapLoginShell(shell, innerScript), strings.NewReader(envScript))
	if err != nil {
		return 0, fmt.Errorf("ssh: launch agentctl: %w (stderr: %s)", err, strings.TrimSpace(stderr))
	}
	pid, err = strconv.Atoi(strings.TrimSpace(out))
	if err != nil {
		return 0, fmt.Errorf("ssh: agentctl wrapper returned non-numeric pid %q", out)
	}

	return awaitRemoteAgentctlReady(
		ctx, client, sessionDir, port, pid, sshAgentctlReadyTimeout, sshAgentctlReadyPoll, log,
	)
}

// awaitRemoteAgentctlReady polls the on-disk log for the "bound successfully"
// line; until then the process is starting up and a port-forward connect
// would race the bind. timeout/poll are parameters (rather than reading the
// package constants directly) so tests can exercise the timeout path without
// waiting on the real 30s budget.
func awaitRemoteAgentctlReady(
	ctx context.Context,
	client *ssh.Client,
	sessionDir string,
	port, pid int,
	timeout, poll time.Duration,
	log *logger.Logger,
) (int, error) {
	platform := sshPlatformFromMetadata(nil, sessionDir)
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		logOut := readRemoteAgentctlLogTail(ctx, client, sessionDir, 0)
		if strings.Contains(logOut, "HTTP server bound successfully") {
			log.Info("agentctl started on remote",
				zap.Int("port", port),
				zap.Int("pid", pid),
				zap.String("session_dir", sessionDir))
			return pid, nil
		}
		if strings.Contains(logOut, "HTTP server failed to bind") {
			return 0, fmt.Errorf(
				"%w (port %d); log:\n%s", errSSHAgentctlPortInUse, port,
				lastLines(logOut, sshAgentctlLogTailLines))
		}
		// Also catch "exited without binding" via pid check — if the wrapper
		// exited before logging, kill -0 / Get-Process confirms absence and we fail fast.
		alive, probeErr := probeRemoteAgentctlLiveness(ctx, client, pid, platform)
		if !alive {
			if probeErr != nil {
				return pid, fmt.Errorf(
					"ssh: agentctl readiness probe failed: %w; log tail:\n%s",
					probeErr, lastLines(logOut, sshAgentctlLogTailLines))
			}
			return 0, fmt.Errorf(
				"ssh: agentctl exited before becoming ready; log tail:\n%s",
				lastLines(logOut, sshAgentctlLogTailLines))
		}
		time.Sleep(poll)
	}
	tail := readRemoteAgentctlLogTail(ctx, client, sessionDir, 50)
	// The loop above only reaches the deadline after a liveness probe reported
	// the process alive. That probe is not a permanent guarantee, so describe
	// it as alive on the last probe before the deadline. Return its pid so the
	// caller can tear it down instead of leaking it.
	return pid, fmt.Errorf("ssh: agentctl did not become ready within %v; log tail:\n%s",
		timeout, tail)
}

const sshAgentctlLogTailLines = 25

func buildSSHCreateInstanceRequest(
	req *ExecutorCreateRequest,
	workspacePath string,
	agentctlBin string,
) agentctl.CreateInstanceRequest {
	createRequest := agentctl.CreateInstanceRequest{
		ID:                    req.InstanceID,
		ScopedMCPRoutes:       true,
		WorkspacePath:         workspacePath,
		SessionID:             req.SessionID,
		TaskID:                req.TaskID,
		WorkspaceID:           req.WorkspaceID,
		Protocol:              req.Protocol,
		CodexAppServerEnabled: req.CodexAppServerEnabled,
		AgentType:             sshAgentTypeFromReq(req),
		AutoApprovePermissions: autoApprovePermissionsOverride(
			req.AutoApprovePermissions,
			req.AutoApprovePermissionsOverride,
		),
		McpServers:                 req.McpServers,
		McpMode:                    req.McpMode,
		PromptSuggestions:          req.PromptSuggestions,
		CopilotNativeSessionEvents: req.CopilotNativeSessionEvents,
		SessionNotices:             req.SessionNotices,
		McpProviders:               req.McpProviders,
		RichOutputPublication:      req.RichOutputPublication,
		McpProfile:                 req.McpProfile,
		NamespacesMCPToolsByServer: namespacesMCPToolsByServerFromReq(req),
		RequiresProcessKill:        requiresProcessKillFromReq(req),
		OfflineBudgetMinutes:       offlineBudgetFromMetadata(req.Metadata),
		StripEnv:                   stripEnvFromReq(req),
		ProviderGatewayAuth:        req.ProviderGatewayAuth,
		BaseBranches:               getMetadataStringMap(req.Metadata, MetadataKeyBaseBranches),
		RemoteContributions:        req.RemoteContributions,
		ContributionDestinations:   req.ContributionDestinations,
		ComparisonTargets:          req.ComparisonTargets,
		DeliveryStreamID:           req.DeliveryStreamID,
		DeliveryJournalSetAsideID:  req.DeliveryJournalSetAsideID,
		DeliveryIncarnationID:      req.DeliveryIncarnationID,
		DeliveryHarnessGeneration:  req.DeliveryHarnessGeneration,
		Env:                        selectedCheckoutAgentEnv(sshRemoteContributionEnv(req, agentctlBin), req.Metadata),
		OpenCodePluginRuntime:      req.OpenCodePluginRuntime,
	}
	recordedJournalPath := strings.TrimSpace(getMetadataString(req.Metadata, MetadataKeyDurableJournalPath))
	missingRetainedJournal := req.PreviousExecutionID != "" && recordedJournalPath == ""
	missingPromisedJournal := recordedJournalPath == "" &&
		strings.EqualFold(getMetadataString(req.Metadata, MetadataKeyDeliveryRetention), DeliveryRetentionJournaled)
	if req.DurableJournalOwnerID != "" && journal.ValidOwnerID(req.DurableJournalOwnerID) &&
		!missingRetainedJournal && !missingPromisedJournal {
		// The SSH task directory is the stable remote environment. Keep the
		// journal below it so agentctl replacement does not move delivery state
		// with the process or session directory.
		createRequest.DurableJournalPath = joinRemotePath(
			workspacePath, ".kandev", "agentctl-journals", req.DurableJournalOwnerID, "delivery.bbolt",
		)
		createRequest.DurableJournalInitialize = cloneBoolPointer(req.DurableJournalInitialize)
	}
	applyAgentAuthPolicyToCreateRequest(&createRequest, req)
	return createRequest
}

// createRemoteAgentInstance creates a per-session agent instance on the
// remote agentctl control server by POSTing to /api/v1/instances over a
// direct-tcpip channel through the existing SSH client — no second port
// forward, and no dependency on remote curl. Returns the per-instance port
// the SSH executor should later forward + dial for ACP / workspace traffic.
// Mirrors what executor_sprites.go does inside its sprite.
func createRemoteAgentInstance(
	ctx context.Context,
	client *ssh.Client,
	controlPort int,
	workspacePath string,
	agentctlBin string,
	req *ExecutorCreateRequest,
	authToken string,
	log *logger.Logger,
) (*agentctl.CreateInstanceResponse, error) {
	// HTTP-over-direct-tcpip: every request dials a fresh SSH channel to the
	// remote control port. Keep-alives are disabled so the channel closes
	// after the response.
	httpClient := &http.Client{
		Timeout: 30 * time.Second,
		Transport: &http.Transport{
			DialContext: func(_ context.Context, _, _ string) (net.Conn, error) {
				return client.Dial("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(controlPort)))
			},
			DisableKeepAlives: true,
		},
	}

	if err := requireSSHBuiltinHelper(ctx, httpClient, controlPort, authToken, req); err != nil {
		return nil, err
	}
	body, err := json.Marshal(buildSSHCreateInstanceRequest(req, workspacePath, agentctlBin))
	if err != nil {
		return nil, fmt.Errorf("ssh: marshal create-instance: %w", err)
	}

	url := fmt.Sprintf("http://127.0.0.1:%d/api/v1/instances", controlPort)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("ssh: build create-instance request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	setSSHControlAuthorization(httpReq, authToken)

	httpResp, err := httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("ssh: create-instance dial: %w", err)
	}
	defer func() { _ = httpResp.Body.Close() }()

	respBody, err := io.ReadAll(httpResp.Body)
	if err != nil {
		return nil, fmt.Errorf("ssh: read create-instance response: %w", err)
	}
	if httpResp.StatusCode >= http.StatusBadRequest {
		return nil, fmt.Errorf("ssh: create-instance returned %d: %s", httpResp.StatusCode, strings.TrimSpace(string(respBody)))
	}

	var resp agentctl.CreateInstanceResponse
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return nil, fmt.Errorf("ssh: parse create-instance response: %w (body: %s)", err, string(respBody))
	}
	if resp.Port == 0 {
		return nil, fmt.Errorf("ssh: create-instance returned port 0 (body: %s)", string(respBody))
	}
	log.Info("created remote agent instance",
		zap.Int("control_port", controlPort),
		zap.Int("instance_port", resp.Port),
		zap.String("instance_id", resp.ID))
	return &resp, nil
}

func setSSHControlAuthorization(req *http.Request, token string) {
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
}

// errSSHAgentctlHandshakeRejected marks a handshake that reached a listener —
// this launch's own freshly-started agentctl or a stale one left on the same
// port — that rejected the nonce. Mirrors the errSSHAgentctlPortInUse idiom:
// the caller uses errors.Is to decide whether a fresh instance is worth
// retrying, as opposed to a transport failure or a malformed response.
var errSSHAgentctlHandshakeRejected = errors.New("ssh: agentctl handshake rejected")

// sshControlHandshakeResult is the authenticated launch response. Token is
// always present; Launch carries the controller's self-captured proof for a
// managed SSH launch that requested one.
type sshControlHandshakeResult struct {
	Token  string
	Launch *sshlaunch.Receipt
}

func remoteControlHandshake(ctx context.Context, client *ssh.Client, controlPort int, nonce string) (sshControlHandshakeResult, error) {
	body, err := json.Marshal(map[string]string{"nonce": nonce})
	if err != nil {
		return sshControlHandshakeResult{}, err
	}
	httpClient := remoteControlHTTPClient(client, controlPort)
	defer httpClient.CloseIdleConnections()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, fmt.Sprintf("http://127.0.0.1:%d/auth/handshake", controlPort), bytes.NewReader(body))
	if err != nil {
		return sshControlHandshakeResult{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := httpClient.Do(req)
	if err != nil {
		return sshControlHandshakeResult{}, fmt.Errorf("ssh: agentctl handshake: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusForbidden {
		// 403 is exactly ConsumeNonce rejecting the nonce (control_server.go) —
		// the one case worth a fresh instance and a retry.
		return sshControlHandshakeResult{}, fmt.Errorf("%w: status %d", errSSHAgentctlHandshakeRejected, resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		// Any other non-200 (400/404/500/...) is not the nonce rejection and
		// must not trigger retryAgentctlHandshake's retry — that would cost
		// up to sshAgentctlHandshakeAttempts full start-agentctl-and-tear-down
		// cycles for a failure a fresh instance can't fix.
		return sshControlHandshakeResult{}, fmt.Errorf("ssh: agentctl handshake: unexpected status %d", resp.StatusCode)
	}
	var result struct {
		Token  string             `json:"token"`
		Launch *sshlaunch.Receipt `json:"launch"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil || result.Token == "" {
		return sshControlHandshakeResult{}, errors.New("ssh: agentctl handshake returned no token")
	}
	return sshControlHandshakeResult{Token: result.Token, Launch: result.Launch}, nil
}

// readRemoteAgentctlLogTail best-effort reads the tail of the current
// session's agentctl.log, for attaching to a diagnosable error. Errors are
// swallowed — a missing or unreadable log must not mask the real failure.
func readRemoteAgentctlLogTail(ctx context.Context, client *ssh.Client, sessionDir string, lines int) string {
	if isWindowsRemotePath(sessionDir) {
		logText := readRemoteWindowsAgentctlLog(ctx, client, sessionDir)
		if lines > 0 {
			return lastLines(logText, lines)
		}
		return logText
	}
	command := "cat " + shellQuote(sessionDir+"/agentctl.log")
	if lines > 0 {
		command = "tail -n " + strconv.Itoa(lines) + " " + shellQuote(sessionDir+"/agentctl.log")
	}
	tail, _, _ := runSSHCommand(ctx, client, command+" 2>/dev/null")
	return tail
}

const sshAgentctlHandshakeAttempts = 3

// sshAgentctlHandshakeRetryDelay is the pause between handshake retry
// attempts. Sized against the operator-measured trigger on the SSH remote:
// two independent launches within ~15-30s of each other race the picked
// port's bootstrap nonce, and the loser gets rejected. The prior zero-delay
// retry burned all sshAgentctlHandshakeAttempts in under a second — well
// inside that window — so it could not durably escape the race it exists to
// recover from. Waiting this long between attempts gives a concurrently
// launching sibling time to finish (or fail) and vacate the port before the
// next attempt.
const sshAgentctlHandshakeRetryDelay = 15 * time.Second

// retryAgentctlHandshake calls attempt up to sshAgentctlHandshakeAttempts
// times, tearing down and retrying only when attempt fails with
// errSSHAgentctlHandshakeRejected — the observed shape when a handshake
// reaches a listener other than the agentctl this launch just started (a
// stale process left on the picked port). Any other failure (bind
// exhaustion, transport, a malformed response) is terminal and returned
// immediately after tearing down anything attempt already started (pid > 0).
// A teardown error is terminal too, because the next attempt would reuse the
// same session directory while the old process may still own its pid and log.
// delay is called between attempts (not after the last one) and is injectable
// so tests can run the retry loop without waiting on the real backoff; ctx
// cancellation during the wait aborts the retry immediately.
func retryAgentctlHandshake[T any](
	ctx context.Context,
	attempt func() (port, pid int, value T, err error),
	teardown func(port, pid int) error,
	delay func(ctx context.Context, d time.Duration) error,
) (port, pid int, value T, err error) {
	var lastErr error
	var zero T
	for i := range sshAgentctlHandshakeAttempts {
		port, pid, value, err = attempt()
		if err == nil {
			return port, pid, value, nil
		}
		if pid > 0 {
			if teardownErr := teardown(port, pid); teardownErr != nil {
				return 0, 0, zero, fmt.Errorf(
					"ssh: agentctl teardown after attempt %d: %w",
					i+1, errors.Join(teardownErr, err))
			}
		}
		// teardown removes sessionDir. startRemoteAgentctl recreates it before
		// each new pid/log pair, so every retry starts with a clean directory.
		if !errors.Is(err, errSSHAgentctlHandshakeRejected) {
			return 0, 0, zero, err
		}
		lastErr = err
		if i < sshAgentctlHandshakeAttempts-1 {
			if derr := delay(ctx, sshAgentctlHandshakeRetryDelay); derr != nil {
				return 0, 0, zero, fmt.Errorf("ssh: agentctl handshake retry cancelled: %w", derr)
			}
		}
	}
	return 0, 0, zero, fmt.Errorf(
		"ssh: agentctl exhausted %d handshake attempts: %w",
		sshAgentctlHandshakeAttempts, lastErr,
	)
}

// sleepOrContextDone blocks for d or until ctx is cancelled, whichever comes
// first. Shared delay primitive for retryAgentctlHandshake's production caller.
func sleepOrContextDone(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func remoteControlHTTPClient(client *ssh.Client, controlPort int) *http.Client {
	return &http.Client{Timeout: 30 * time.Second, Transport: &http.Transport{
		DialContext: func(_ context.Context, _, _ string) (net.Conn, error) {
			return client.Dial("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(controlPort)))
		},
		DisableKeepAlives: true,
	}}
}

// sshRemoteAgentCredentialEnvKeys are the agent-authentication environment
// variables forwarded to the remote agent instance. Unlike containerized
// executors (Docker/Sprites) the SSH executor's CreateInstanceRequest never
// carried Env, so env-authenticated agents — notably claude-acp, which reads
// CLAUDE_CODE_OAUTH_TOKEN, not a credentials file — failed with "Authentication
// required" on every SSH remote. We forward ONLY this credential allowlist (not
// the control plane's HOME/PATH/etc., which would break a different remote).
// Credential env var names. Named constants keep each string single-sourced
// (several also appear in the Docker/Sprites credential paths) so goconst stays
// satisfied and the allowlist reads as intent rather than magic strings.
const (
	envKeyClaudeCodeOAuthToken = "CLAUDE_CODE_OAUTH_TOKEN"
	envKeyAnthropicAPIKey      = "ANTHROPIC_API_KEY"
	envKeyOpenAIAPIKey         = "OPENAI_API_KEY"
	envKeyGeminiAPIKey         = "GEMINI_API_KEY"
	envKeyGoogleAPIKey         = "GOOGLE_API_KEY"
	envKeyOpenRouterAPIKey     = "OPENROUTER_API_KEY"
	envKeyCursorAPIKey         = "CURSOR_API_KEY"
	envKeyCopilotGitHubToken   = "COPILOT_GITHUB_TOKEN"
	envKeyAugmentSessionAuth   = "AUGMENT_SESSION_AUTH"
	envKeyMetaAPIKey           = "META_API_KEY"
	envKeyGroqAPIKey           = "GROQ_API_KEY"
	envKeyWindsurfAPIKey       = "WINDSURF_API_KEY"
	envKeyXAIAPIKey            = "XAI_API_KEY"
	envKeyGitHubToken          = "GITHUB_TOKEN"
	envKeyGHToken              = "GH_TOKEN"
	envKeyGitLabToken          = "GITLAB_TOKEN"
	envKeyGitLabHost           = "GITLAB_HOST"
	envKeyKandevGitLabHost     = "KANDEV_GITLAB_HOST"
	envKeyMCPTimeout           = "MCP_TIMEOUT"
	envKeyMCPToolTimeout       = "MCP_TOOL_TIMEOUT"
	envKeyKandevAPIURL         = "KANDEV_API_URL"
	envKeyKandevAPIKey         = "KANDEV_API_KEY"
	envKeyKandevRunToken       = "KANDEV_RUN_TOKEN"
	envKeyKandevCLI            = "KANDEV_CLI"
	envKeyKandevAgentID        = "KANDEV_AGENT_ID"
	envKeyKandevAgentName      = "KANDEV_AGENT_NAME"
	envKeyKandevWorkspaceID    = "KANDEV_WORKSPACE_ID"
	envKeyKandevRunID          = "KANDEV_RUN_ID"
	envKeyKandevTaskID         = "KANDEV_TASK_ID"
	envKeyKandevWakeReason     = "KANDEV_WAKE_REASON"
	envKeyKandevWakeCommentID  = "KANDEV_WAKE_COMMENT_ID"
	envKeyKandevWakePayload    = "KANDEV_WAKE_PAYLOAD_JSON"
)

var sshRemoteAgentCredentialEnvKeys = []string{
	envKeyClaudeCodeOAuthToken,
	envKeyAnthropicAPIKey,
	envKeyOpenAIAPIKey,
	envKeyGeminiAPIKey,
	envKeyGoogleAPIKey,
	envKeyOpenRouterAPIKey,
	envKeyCursorAPIKey,
	envKeyCopilotGitHubToken,
	envKeyAugmentSessionAuth,
	envKeyMetaAPIKey,
	envKeyGroqAPIKey,
	envKeyWindsurfAPIKey,
	envKeyXAIAPIKey,
	envKeyGitHubToken,
	envKeyGHToken,
	envKeyGitLabToken,
	envKeyGitLabHost,
	envKeyKandevGitLabHost,
}

// sshRemoteAgentRuntimeEnvKeys are resolved runtime contract values that must
// reach the remote agent process after profile and agent precedence is applied.
var sshRemoteAgentRuntimeEnvKeys = []string{
	envKeyMCPTimeout,
	envKeyMCPToolTimeout,
	envKeyKandevAPIURL,
	envKeyKandevAPIKey,
	envKeyKandevRunToken,
	envKeyKandevCLI,
	envKeyKandevAgentID,
	envKeyKandevAgentName,
	envKeyKandevWorkspaceID,
	envKeyKandevRunID,
	envKeyKandevTaskID,
	envKeyKandevWakeReason,
	envKeyKandevWakeCommentID,
	envKeyKandevWakePayload,
}

// sshRemoteAgentEnv builds the env map sent to the remote agent instance. Each
// credential key is taken ONLY from the resolved request env — credentials the
// orchestrator explicitly resolved for this executor/session (profile env vars,
// profile remote_auth_secrets, or the GITHUB_TOKEN resolution chain, see the
// orchestrator's applyContainerCredentials). It deliberately does NOT fall back
// to the control plane's own process environment: that would forward whatever the kandev host
// happens to have exported (OPENAI_API_KEY, GITHUB_TOKEN, …) to any SSH host the
// executor connects to, bypassing per-executor credential scoping. Empty values
// are skipped so we never clobber a remote-side value with a blank.
func sshRemoteAgentEnv(req *ExecutorCreateRequest) map[string]string {
	if req == nil || req.Env == nil {
		return nil
	}
	env := make(map[string]string)
	for _, key := range sshRemoteAgentCredentialEnvKeys {
		if val := req.Env[key]; val != "" {
			env[key] = val
		}
	}
	for _, key := range sshRemoteAgentRuntimeEnvKeys {
		if val := req.Env[key]; val != "" {
			env[key] = val
		}
	}
	// Keep an explicit profile configuration path intact. Mode application no
	// longer creates or redirects this directory.
	if configDir := req.Env["CLAUDE_CONFIG_DIR"]; configDir != "" {
		env["CLAUDE_CONFIG_DIR"] = configDir
	}
	// The executor-generated private state directory is not a credential, but
	// it must reach the remote agent process unchanged.
	if req.StateLayout == string(models.TaskSessionStateLayoutDurableStateV1) && req.AgentConfig != nil {
		if spec := agents.StateSpecFor(req.AgentConfig); spec != nil {
			if dir := req.Env[spec.StateEnvVar]; dir != "" {
				env[spec.StateEnvVar] = dir
			}
		}
	}
	for key, value := range managedGitHubBrokerEnv(req.Env) {
		env[key] = value
	}
	// GitLab workspace credentials use the indexed Git config helper rather
	// than a GitHub broker lease. Preserve that credential-free routing shape
	// for the remote agentctl process as well.
	copyIndexedGitConfig(req.Env, env)

	for _, key := range req.ApprovedSecretEnvKeys {
		if !posixSSHEnvIdentifier.MatchString(key) {
			continue
		}
		// Repository approval grants forwarding of an otherwise non-managed
		// key; it must never replace a credential or broker value selected by
		// the executor composition boundary.
		if _, exists := env[key]; exists {
			continue
		}
		if value := req.Env[key]; value != "" {
			env[key] = value
		}
	}
	if suppressDirectProviderCredentials(req) {
		filterProviderEnvByKeys(env, req.AgentProviderEnvKeys, req.AgentProviderEnvKeyPrefixes)
	}
	if len(env) == 0 {
		return nil
	}
	return env
}

// reconcileRemoteDurableState captures the remote inventory, reads the
// current authoritative keep set through keepHashesFn, and calls the
// authenticated control boundary over the existing SSH connection. The remote
// root is fixed at provisioning; only canonical hashes cross the wire.
func reconcileRemoteDurableState(
	ctx context.Context,
	client *ssh.Client,
	controlPort int,
	authToken string,
	keepHashesFn func(context.Context) ([]string, error),
) error {
	httpClient := remoteControlHTTPClient(client, controlPort)
	inventoryReq, err := http.NewRequestWithContext(ctx, http.MethodGet,
		fmt.Sprintf("http://127.0.0.1:%d/api/v1/durable-state/candidates", controlPort), nil)
	if err != nil {
		return err
	}
	applyRemoteControlAuth(inventoryReq, authToken)
	inventoryResp, err := httpClient.Do(inventoryReq)
	if err != nil {
		return err
	}
	defer func() { _ = inventoryResp.Body.Close() }()
	if inventoryResp.StatusCode != http.StatusOK {
		return fmt.Errorf("durable state candidates returned status %d", inventoryResp.StatusCode)
	}
	var inventory struct {
		Owner      string   `json:"owner"`
		Generation string   `json:"generation"`
		Candidates []string `json:"candidates"`
	}
	if err := json.NewDecoder(inventoryResp.Body).Decode(&inventory); err != nil {
		return err
	}
	if keepHashesFn == nil {
		return errors.New("durable state keep set is required")
	}
	keepHashes, err := keepHashesFn(ctx)
	if err != nil {
		return err
	}
	body, err := json.Marshal(struct {
		Owner      string   `json:"owner"`
		Generation string   `json:"generation"`
		Candidates []string `json:"candidates"`
		KeepHashes []string `json:"keep_hashes"`
	}{
		Owner: inventory.Owner, Generation: inventory.Generation,
		Candidates: inventory.Candidates, KeepHashes: keepHashes,
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		fmt.Sprintf("http://127.0.0.1:%d/api/v1/durable-state/reconcile", controlPort),
		bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	applyRemoteControlAuth(req, authToken)
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("durable state reconcile returned status %d", resp.StatusCode)
	}
	return nil
}

func applyRemoteControlAuth(req *http.Request, token string) {
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
}

// sshAgentTypeFromReq returns the agent type ID for the create-instance call,
// or empty when the request didn't carry an agent config.
func sshAgentTypeFromReq(req *ExecutorCreateRequest) string {
	if req == nil || req.AgentConfig == nil {
		return ""
	}
	return req.AgentConfig.ID()
}

// pickRemoteAgentctlPort returns a port in [40000, 60000). The kandev backend
// picks per session; agentctl honors AGENTCTL_PORT. Uses math/rand/v2 so two
// concurrent CreateInstance calls don't collide (UnixNano%20000 cycles in
// ~20µs, which is well within the window between back-to-back launches on a
// fast machine). A residual collision still surfaces as a clear bind failure
// and the caller can retry.
func pickRemoteAgentctlPort() int {
	return 40000 + mrand.IntN(20000)
}

const sshAgentctlStopPollAttempts = 50

// stopRemoteAgentctl stops a remote agentctl by PID, waits for graceful exit,
// escalates if necessary, and only then removes the session runtime dir.
func stopRemoteAgentctl(ctx context.Context, client *ssh.Client, sessionDir string, pid int) error {
	if isWindowsRemotePath(sessionDir) {
		return stopRemoteWindowsAgentctl(ctx, client, sessionDir, pid)
	}
	_, _, err := runSSHCommand(ctx, client, remoteAgentctlStopCommand(sessionDir, pid))
	return err
}

//nolint:dupword // shell branches contain repeated `fi` tokens.
func remoteAgentctlStopCommand(sessionDir string, pid int) string {
	removeSessionDir := removeRemoteDirCommand(sessionDir)
	if pid <= 0 {
		return removeSessionDir
	}
	return fmt.Sprintf(`if kill %[1]d 2>/dev/null; then
  attempt=0
  while kill -0 %[1]d 2>/dev/null && [ "$attempt" -lt %[2]d ]; do
    sleep 0.1
    attempt=$((attempt + 1))
  done
  if kill -0 %[1]d 2>/dev/null; then
    if ! kill -9 %[1]d 2>/dev/null && kill -0 %[1]d 2>/dev/null; then
      echo "failed to terminate remote agentctl pid %[1]d" >&2
      exit 1
    fi
  fi
else
  if kill -0 %[1]d 2>/dev/null; then
    echo "failed to signal remote agentctl pid %[1]d" >&2
    exit 1
  fi
fi
if kill -0 %[1]d 2>/dev/null; then
  echo "remote agentctl pid %[1]d is still running" >&2
  exit 1
fi
%[3]s`, pid, sshAgentctlStopPollAttempts, removeSessionDir)
}

// removeRemoteDirCommand builds the shell command that reclaims a remote
// session directory on its own, independent of whether a process is stopped.
func removeRemoteDirCommand(dir string) string {
	return "rm -rf " + shellQuote(dir)
}

// removeRemoteDir removes a remote session directory on either host family.
func removeRemoteDir(ctx context.Context, client *ssh.Client, dir string) error {
	if isWindowsRemotePath(dir) {
		_, _, err := runPowerShell(ctx, client, defaultWindowsLoginShell, removeWindowsRemoteDirScript(cleanWindowsRemotePath(dir)), false)
		return err
	}
	_, _, err := runSSHCommand(ctx, client, removeRemoteDirCommand(dir))
	return err
}

// verifyRemoteAgentctlIdentity confirms that a pid recovered from persisted
// executors_running metadata still belongs to the agentctl this row
// describes, before that pid is signalled. A persisted row can outlive a
// remote host reboot, at which point the pid is guaranteed stale, and PID
// reuse by an unrelated process owned by the same SSH user is a real risk on
// a shared runner — probeRemoteAgentctlLiveness alone only proves *some*
// process holds the pid, not that it is ours.
//
// There are exactly two proven outcomes; everything else is an error.
//
//   - (false, nil) — proven abandoned: the pid is gone, or it is held by
//     something that is not an agentctl under this row's taskDir. Nothing to
//     signal, and this row's session directory is the caller's to reclaim.
//   - (true, nil) — proven ours: the remote command line names agentctl with
//     this row's taskDir as its --workdir, and the session directory's own
//     pidfile names the same pid. Safe to signal.
//
// An error means identity is unproven: an SSH-level fault, a `ps` that failed
// for any reason other than the pid being absent, or a pidfile that could not
// be read or disagreed. Unproven is not abandoned — it is equally consistent
// with "our live agentctl whose directory we cannot read" and with "a
// directory that now belongs to a newer launch". The caller must therefore
// signal nothing, remove nothing, and preserve the row, exactly as it would
// for a failed stop.
//
// Note the limit of the pidfile leg: it bounds divergence between the row and
// its session directory, but it cannot detect PID reuse where the recycled
// pid equals this row's own persisted pid, because the pidfile and the
// persisted pid are both written from the same launch.
func verifyRemoteAgentctlIdentity(ctx context.Context, client *ssh.Client, pid int, sessionDir, taskDir string) (bool, error) {
	if pid <= 0 {
		return false, nil
	}
	if isWindowsRemotePath(sessionDir) || isWindowsRemotePath(taskDir) {
		return verifyRemoteWindowsAgentctlIdentity(ctx, client, pid, sessionDir, taskDir)
	}
	stdout, stderr, err := runSSHCommand(ctx, client, remoteProcessCommandLineCommand(pid))
	if err != nil {
		var exitErr *ssh.ExitError
		if !errors.As(err, &exitErr) {
			return false, remoteProcessProbeError("ps -p", pid, err, stderr)
		}
		if !remotePsProbeConfirmsAbsence(stdout, stderr) {
			return false, remoteProcessProbeError("ps -p", pid, err, stderr)
		}
		return verifyAbandonedRemoteAgentctlDirectory(ctx, client, pid, sessionDir)
	}
	return confirmRemoteAgentctlIdentity(ctx, client, pid, sessionDir, remoteAgentctlCommandLineMatches(stdout, taskDir))
}

// confirmRemoteAgentctlIdentity finishes an identity check for a live pid:
// a command line that is not this row's agentctl means the pid is abandoned,
// and a matching one still needs the session pidfile to name it.
func confirmRemoteAgentctlIdentity(ctx context.Context, client *ssh.Client, pid int, sessionDir string, commandLineMatches bool) (bool, error) {
	if !commandLineMatches {
		return verifyAbandonedRemoteAgentctlDirectory(ctx, client, pid, sessionDir)
	}
	if err := remoteAgentctlPidFileConfirms(ctx, client, sessionDir, pid); err != nil {
		return false, err
	}
	return true, nil
}

func verifyAbandonedRemoteAgentctlDirectory(ctx context.Context, client *ssh.Client, pid int, sessionDir string) (bool, error) {
	filePID, present, err := readRemoteAgentctlPidFile(ctx, client, sessionDir)
	if err != nil {
		return false, err
	}
	if !present {
		return false, nil
	}
	if filePID != pid {
		return false, fmt.Errorf("remote pidfile %s names pid %d, not %d", joinRemotePath(sessionDir, "agentctl.pid"), filePID, pid)
	}
	return false, nil
}

func remoteProcessCommandLineCommand(pid int) string {
	// BusyBox ps (used by Alpine-based SSH targets) does not support the
	// procps/macOS `-p` selector. Prefer the precise selector when available,
	// then read Linux's per-process argv as a portable fallback. Keep an absent
	// PID as an empty, non-zero result so remotePsProbeConfirmsAbsence can still
	// distinguish it from a probe error. If neither mechanism is available,
	// return stderr and fail closed rather than treating the process as absent.
	//
	// A `ps -p` failure is ambiguous by itself: it means either "no process
	// with this pid" or "this ps build doesn't understand -p at all". Probing
	// the caller's own pid (always alive) with the same selector tells them
	// apart — if `-p` finds the shell running this very script, it is
	// supported, so the original failure was a genuine miss and the pid is
	// confirmed absent. This is what lets a host with a working `-p` but no
	// /proc (macOS) confirm absence instead of falling into the /proc branch
	// below and failing the identity probe closed on every exited pid.
	return fmt.Sprintf(`ps -p %[1]d -o command= 2>/dev/null || {
  if ps -p $$ -o pid= >/dev/null 2>&1; then
    exit 1
  fi
  if [ ! -d /proc ]; then
    echo "process identity probe unavailable: ps does not support -p and /proc is absent" >&2
    exit 2
  fi
  if [ -e /proc/%[1]d/cmdline ]; then
    tr '\000' ' ' < /proc/%[1]d/cmdline
  else
    exit 1
  fi
}`, pid)
}

func remoteAgentctlCommandLineMatches(commandLine, taskDir string) bool {
	line := strings.TrimSpace(commandLine)
	if line == "" || taskDir == "" || !strings.Contains(line, "agentctl") {
		return false
	}
	return commandLineHasFlagValue(line, "--workdir", taskDir)
}

// commandLineHasFlagValue reports whether a `ps` command line passes value as
// the whole value of flag. The value must end at a word boundary: a plain
// substring test would also accept a sibling directory that merely starts
// with this row's taskDir, and signalling on that evidence would kill another
// task's agentctl.
func commandLineHasFlagValue(line, flag, value string) bool {
	for _, needle := range []string{flag + " " + value, flag + "=" + value} {
		for offset := 0; ; {
			index := strings.Index(line[offset:], needle)
			if index < 0 {
				break
			}
			end := offset + index + len(needle)
			if end == len(line) || line[end] == ' ' || line[end] == '\t' {
				return true
			}
			offset = end
		}
	}
	return false
}

// remoteAgentctlPidFileConfirms requires the session directory's own pidfile,
// written by the launch wrapper at <sessionDir>/agentctl.pid (see
// startRemoteAgentctlOnPort), to name the pid that is about to be signalled.
// Only a confirmed match returns nil. A pidfile that cannot be read, does not
// parse, or names a different pid is an error and never a mismatch verdict,
// because the caller reclaims the session directory on a mismatch and that
// directory may belong to a live process.
func remoteAgentctlPidFileConfirms(ctx context.Context, client *ssh.Client, sessionDir string, pid int) error {
	filePID, present, err := readRemoteAgentctlPidFile(ctx, client, sessionDir)
	if err != nil {
		return err
	}
	if !present {
		return fmt.Errorf("%w: %s", errSSHRemoteSessionDirectoryMissing, sessionDir)
	}
	if filePID != pid {
		return fmt.Errorf("remote pidfile %s names pid %d, not %d", joinRemotePath(sessionDir, "agentctl.pid"), filePID, pid)
	}
	return nil
}

func readRemoteAgentctlPidFile(ctx context.Context, client *ssh.Client, sessionDir string) (int, bool, error) {
	if strings.TrimSpace(sessionDir) == "" {
		return 0, false, errors.New("remote agentctl pidfile check: no session directory")
	}
	if isWindowsRemotePath(sessionDir) {
		return readRemoteWindowsAgentctlPidFile(ctx, client, sessionDir)
	}
	path := sessionDir + "/agentctl.pid"
	stdout, stderr, err := runSSHCommand(ctx, client, "cat -- "+shellQuote(path))
	if err != nil {
		exists, existsErr := remoteSessionDirExists(ctx, client, sessionDir)
		if existsErr != nil {
			return 0, false, existsErr
		}
		if !exists {
			return 0, false, nil
		}
		if detail := strings.TrimSpace(stderr); detail != "" {
			return 0, false, fmt.Errorf("remote cat %s failed: %w (stderr: %s)", path, err, detail)
		}
		return 0, false, fmt.Errorf("remote cat %s failed: %w", path, err)
	}
	content := strings.TrimSpace(stdout)
	filePID, err := strconv.Atoi(content)
	if err != nil {
		return 0, false, fmt.Errorf("remote pidfile %s does not name a pid: %q", path, content)
	}
	if filePID <= 0 {
		return 0, false, fmt.Errorf("remote pidfile %s contains non-positive pid %d", path, filePID)
	}
	return filePID, true, nil
}

func remoteSessionDirExists(ctx context.Context, client *ssh.Client, sessionDir string) (bool, error) {
	_, stderr, err := runSSHCommand(ctx, client, "test -d "+shellQuote(sessionDir))
	if err == nil {
		return true, nil
	}
	var exitErr *ssh.ExitError
	if errors.As(err, &exitErr) && strings.TrimSpace(stderr) == "" {
		return false, nil
	}
	if detail := strings.TrimSpace(stderr); detail != "" {
		return false, fmt.Errorf("remote test -d %s failed: %w (stderr: %s)", sessionDir, err, detail)
	}
	return false, fmt.Errorf("remote test -d %s failed: %w", sessionDir, err)
}

// probeRemoteAgentctlLiveness distinguishes a completed remote process probe
// from an SSH failure that leaves the process state unknown.
func probeRemoteAgentctlLiveness(ctx context.Context, client *ssh.Client, pid int, platform SSHRemotePlatform) (bool, error) {
	if pid <= 0 {
		return false, nil
	}
	if isWindowsRemotePlatform(platform) {
		return probeRemoteWindowsAgentctlLiveness(ctx, client, pid)
	}
	_, stderr, err := runSSHCommand(ctx, client, fmt.Sprintf("kill -0 %d", pid))
	if err == nil {
		return true, nil
	}
	var exitErr *ssh.ExitError
	if errors.As(err, &exitErr) {
		if remoteProcessProbeConfirmsAbsence(stderr) {
			return false, nil
		}
		return false, remoteProcessProbeError("kill -0", pid, err, stderr)
	}
	return false, err
}

func remoteProcessProbeConfirmsAbsence(stderr string) bool {
	message := strings.ToLower(strings.TrimSpace(stderr))
	return strings.Contains(message, "no such process") ||
		strings.Contains(message, "no such pid") ||
		strings.Contains(message, "esrch")
}

// remotePsProbeConfirmsAbsence distinguishes a `ps -p <pid>` selection miss
// from a genuine probe fault. Unlike `kill -0`, `ps -p <absent-pid> -o
// command=` never writes a "no such process" style message — on every
// observed platform (macOS, procps/Linux) it exits non-zero with both
// stdout and stderr empty. Treating that shape as confirmed absence keeps
// this fail-closed: any real stderr content (a busybox/unsupported flag, a
// permission fault, an SSH-level error) still falls through to an error
// instead of being read as "process gone".
func remotePsProbeConfirmsAbsence(stdout, stderr string) bool {
	if remoteProcessProbeConfirmsAbsence(stderr) {
		return true
	}
	return strings.TrimSpace(stdout) == "" && strings.TrimSpace(stderr) == ""
}

func remoteProcessProbeError(command string, pid int, err error, stderr string) error {
	detail := strings.TrimSpace(stderr)
	if detail == "" {
		return fmt.Errorf("remote %s %d failed: %w", command, pid, err)
	}
	return fmt.Errorf("remote %s %d failed: %w (stderr: %s)", command, pid, err, detail)
}

// isRemoteAgentctlAlive is the best-effort boolean form used by status and
// startup polling, where either absence or an unavailable probe means down.
func isRemoteAgentctlAlive(ctx context.Context, client *ssh.Client, pid int, platform SSHRemotePlatform) bool {
	alive, _ := probeRemoteAgentctlLiveness(ctx, client, pid, platform)
	return alive
}

// SSHPortForwarder fans out incoming local-port connections to a remote port
// over the shared SSH connection using direct-tcpip channels. Each Forwarder
// owns its local listener; closing the Forwarder closes the listener and any
// outstanding channels.
type SSHPortForwarder struct {
	listener   net.Listener
	localPort  int
	remotePort int
	logger     *logger.Logger
	closed     chan struct{}
	// dialMu serializes client.Dial calls. golang.org/x/crypto/ssh's
	// Client.Dial is documented as safe to call concurrently, but in practice
	// the kandev stream-manager opens its workspace + agent streams in
	// parallel — and the second Dial occasionally returns io.EOF as if the
	// channel-open response never came back. Serializing the opens makes
	// the long-lived WS forward reliable; the throughput cost is negligible
	// because channel-open completes in ~1ms.
	dialMu sync.Mutex
}

// StartPortForward opens a fresh 127.0.0.1:<random> listener and tunnels each
// accept to the given remote port over client. Caller MUST call Close when the
// session ends, otherwise both the listener and the SSH channels leak.
func StartPortForward(client *ssh.Client, remotePort int, log *logger.Logger) (*SSHPortForwarder, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("ssh: local listen: %w", err)
	}
	addr := listener.Addr().(*net.TCPAddr)
	fwd := &SSHPortForwarder{
		listener:   listener,
		localPort:  addr.Port,
		remotePort: remotePort,
		logger:     log,
		closed:     make(chan struct{}),
	}
	go fwd.serve(client)
	return fwd, nil
}

func (f *SSHPortForwarder) serve(client *ssh.Client) {
	for {
		local, err := f.listener.Accept()
		if err != nil {
			select {
			case <-f.closed:
				return
			default:
			}
			// Distinguish a permanently-broken listener (closed FD,
			// underlying socket dead) from transient per-accept errors
			// like EMFILE / ECONNABORTED that would orphan the
			// forwarder if we returned. net.ErrClosed is the only
			// error the listener emits after Close, and we already
			// matched <-f.closed for the orderly-close path, so
			// anything else here is a genuine "accept failed once"
			// that we want to log and try again.
			if errors.Is(err, net.ErrClosed) {
				f.logger.Debug("ssh forwarder accept on closed listener", zap.Error(err))
				return
			}
			f.logger.Warn("ssh forwarder accept failed; continuing",
				zap.Int("remote_port", f.remotePort),
				zap.Error(err))
			continue
		}
		go f.handleLocal(client, local)
	}
}

func (f *SSHPortForwarder) handleLocal(client *ssh.Client, local net.Conn) {
	f.dialMu.Lock()
	remote, err := client.Dial("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(f.remotePort)))
	f.dialMu.Unlock()
	if err != nil {
		_ = local.Close()
		f.logger.Warn("ssh forwarder dial remote failed",
			zap.Int("remote_port", f.remotePort),
			zap.String("local_addr", local.LocalAddr().String()),
			zap.String("remote_addr", local.RemoteAddr().String()),
			zap.String("error_type", fmt.Sprintf("%T", err)),
			zap.Error(err))
		return
	}

	// Bidirectional copy. Each io.Copy reads until its source EOFs (kandev
	// or agentctl sends FIN at the application layer) or errors. We use
	// CloseWrite to propagate the half-close cleanly: when local->remote
	// finishes, we tell agentctl "no more data from us" via the SSH channel's
	// EOF without slamming the whole channel shut — that lets agentctl's WS
	// writer finish flushing its pending frames before naturally tearing
	// down its side. Symmetric for the other direction. The final full Close
	// happens via the deferred handler when both goroutines have returned.
	type halfCloser interface{ CloseWrite() error }
	closeWriteHalf := func(c net.Conn) {
		if hc, ok := c.(halfCloser); ok {
			_ = hc.CloseWrite()
		} else {
			_ = c.Close()
		}
	}
	errc := make(chan error, 2)
	go func() {
		_, err := io.Copy(remote, local)
		closeWriteHalf(remote)
		errc <- err
	}()
	go func() {
		_, err := io.Copy(local, remote)
		closeWriteHalf(local)
		errc <- err
	}()
	<-errc
	<-errc
	_ = remote.Close()
	_ = local.Close()
}

// LocalPort returns the local TCP port the forwarder is listening on.
func (f *SSHPortForwarder) LocalPort() int { return f.localPort }

// Close terminates the forwarder. Idempotent.
func (f *SSHPortForwarder) Close() error {
	select {
	case <-f.closed:
		return nil
	default:
		close(f.closed)
	}
	return f.listener.Close()
}

// waitAgentctlHealthy polls http://127.0.0.1:<localPort>/health for up to
// timeout. Used to confirm the forwarded tunnel is wired up after start /
// recovery. An open TCP socket isn't enough — the local port is owned by the
// SSH forwarder, which accepts then dials direct-tcpip to the remote; a TCP
// connect can succeed before the forwarder actually establishes the channel.
// Probe with a real HTTP request and require a 2xx response so a broken
// channel surfaces here instead of at the first agent operation.
func waitAgentctlHealthy(ctx context.Context, localPort int, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	url := fmt.Sprintf("http://127.0.0.1:%d/health", localPort)
	httpClient := &http.Client{Timeout: 5 * time.Second}
	defer httpClient.CloseIdleConnections()

	for time.Now().Before(deadline) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return fmt.Errorf("agentctl health probe: build request: %w", err)
		}
		resp, err := httpClient.Do(req)
		if err == nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()
			if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
	return fmt.Errorf("agentctl on local port %d not reachable", localPort)
}
