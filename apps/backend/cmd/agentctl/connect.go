package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"os"
	"os/signal"
	"os/user"
	"runtime"
	"runtime/debug"
	"strings"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/kandev/kandev/internal/remotemachines/wire"
	"golang.org/x/term"
)

const (
	connectUsage        = "usage: agentctl connect <link-url>"
	claimAttempts       = 5
	exitTerminalState   = 2
	defaultMinBackoff   = time.Second
	defaultMaxBackoff   = 30 * time.Second
	controlDialTimeout  = 15 * time.Second
	controlWriteTimeout = 5 * time.Second
	unknownValue        = "unknown"

	// submitClaim outcomes that are not exit codes.
	claimAccepted = -1
	claimRefused  = -2
)

// connectOptions makes the helper testable without a terminal or signals.
type connectOptions struct {
	linkURL string
	in      io.Reader
	out     io.Writer
	// readSecret reads without echo. It is set only when a person at a terminal
	// can answer, so it also decides whether a refused secret is asked for again.
	readSecret func() (string, error)
	minBackoff time.Duration
	maxBackoff time.Duration
	heartbeat  time.Duration
	liveness   time.Duration
}

// claimClient never follows redirects: the claim body carries the secret, and
// only the confirmed pairing origin may receive it.
var claimClient = &http.Client{
	Timeout:       30 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// runConnectCommand is the `agentctl connect` entry point. The secret is read
// from the terminal without echo, or from one stdin line when stdin is not a
// terminal; it is never accepted from arguments or the environment.
func runConnectCommand(args []string) int {
	if len(args) != 1 {
		fmt.Fprintln(os.Stderr, connectUsage)
		return 64
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	opts := connectOptions{linkURL: args[0], in: os.Stdin, out: os.Stdout}
	if fd := int(os.Stdin.Fd()); term.IsTerminal(fd) {
		// An interrupted password read leaves echo off.
		if state, err := term.GetState(fd); err == nil {
			defer func() { _ = term.Restore(fd, state) }()
		}
		opts.readSecret = func() (string, error) {
			secret, err := term.ReadPassword(fd)
			_, _ = fmt.Fprintln(os.Stdout)
			return string(secret), err
		}
	}
	return runConnect(ctx, opts)
}

type helperSession struct {
	opts       connectOptions
	lines      *bufio.Reader
	pairingURL string
	code       string
	private    ed25519.PrivateKey
	claim      wire.ClaimRequest
	lastState  string
}

func runConnect(ctx context.Context, opts connectOptions) int {
	h, err := newHelperSession(opts)
	if err != nil {
		h.printf("kandev: %v\n", err)
		return 1
	}
	h.printSummary()
	confirmed := false
	for {
		h.claim.Secret, err = h.secret(ctx)
		if ctx.Err() != nil {
			h.printf("\nNot connected.\n")
			return 0
		}
		if err != nil {
			h.printf("kandev: could not read the enrollment secret: %v\n", err)
			return 1
		}
		if !confirmed && !h.confirmed(ctx) {
			h.printf("Not connected.\n")
			return 0
		}
		confirmed = true
		resp, code := h.submitClaim(ctx)
		if code == claimAccepted {
			return h.controlLoop(ctx, resp)
		}
		if code != claimRefused {
			return code
		}
		if opts.readSecret == nil {
			return 1
		}
		h.printf("Enter the secret again, or press Ctrl+C to stop.\n")
	}
}

func newHelperSession(opts connectOptions) (*helperSession, error) {
	if opts.minBackoff == 0 {
		opts.minBackoff = defaultMinBackoff
	}
	if opts.maxBackoff == 0 {
		opts.maxBackoff = defaultMaxBackoff
	}
	if opts.heartbeat == 0 {
		opts.heartbeat = wire.HeartbeatInterval
	}
	if opts.liveness == 0 {
		opts.liveness = wire.LivenessTimeout
	}
	h := &helperSession{opts: opts, lines: bufio.NewReader(opts.in)}
	var err error
	if h.pairingURL, h.code, err = wire.ParseLinkURL(opts.linkURL); err != nil {
		return h, errors.New("the link must use HTTPS, or HTTP on a private address, and end in /m/<code>")
	}
	if !wire.IsSupportedPlatform(runtime.GOOS, runtime.GOARCH) {
		return h, fmt.Errorf("this platform (%s/%s) is not supported; supported: %s", runtime.GOOS, runtime.GOARCH, strings.Join(wire.SupportedPlatforms, ", "))
	}
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return h, err
	}
	h.private = private
	h.claim = wire.ClaimRequest{
		Code: h.code, ClaimID: uuid.NewString(), PublicKey: wire.EncodePublicKey(public),
		Hostname: hostname(), OS: runtime.GOOS, Arch: runtime.GOARCH,
		LocalUser: localUser(), ProjectDir: workingDir(), HelperVersion: helperVersion(),
	}
	return h, nil
}

func (h *helperSession) printf(format string, args ...any) {
	_, _ = fmt.Fprintf(h.opts.out, format, args...)
}

func (h *helperSession) printSummary() {
	public, _ := wire.DecodePublicKey(h.claim.PublicKey)
	h.printf("Kandev remote machine enrollment\n")
	h.printf("  Destination:   %s\n", h.pairingURL)
	h.printf("  Local account: %s\n", h.claim.LocalUser)
	h.printf("  Project:       %s\n", h.claim.ProjectDir)
	h.printf("  Platform:      %s/%s\n", h.claim.OS, h.claim.Arch)
	h.printf("  Fingerprint:   %s\n", wire.Fingerprint(public))
	h.printf("Kandev will reach this machine with this account's privileges.\n")
	h.printf("Approve it in Kandev only if the fingerprint there matches the one above.\n")
}

func (h *helperSession) secret(ctx context.Context) (string, error) {
	h.printf("Enrollment secret: ")
	if h.opts.readSecret != nil {
		return readPrompt(ctx, h.opts.readSecret)
	}
	line, err := readPrompt(ctx, h.readLine)
	h.printf("\n")
	if err != nil && line == "" {
		return "", err
	}
	return line, nil
}

func (h *helperSession) confirmed(ctx context.Context) bool {
	h.printf("Connect this machine to %s? [y/N]: ", h.pairingURL)
	line, _ := readPrompt(ctx, h.readLine)
	if ctx.Err() != nil {
		h.printf("\n")
		return false
	}
	answer := strings.ToLower(line)
	return answer == "y" || answer == "yes"
}

func (h *helperSession) readLine() (string, error) {
	line, err := h.lines.ReadString('\n')
	return strings.TrimSpace(line), err
}

// readPrompt waits for the read or for the context. A blocked terminal read
// cannot be cancelled, so after an interrupt the caller must exit the process.
func readPrompt(ctx context.Context, read func() (string, error)) (string, error) {
	type answer struct {
		text string
		err  error
	}
	answers := make(chan answer, 1)
	go func() {
		text, err := read()
		answers <- answer{text, err}
	}()
	select {
	case a := <-answers:
		return a.text, a.err
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

// submitClaim returns claimAccepted, claimRefused when another secret may
// succeed, or an exit code when the helper must stop.
func (h *helperSession) submitClaim(ctx context.Context) (wire.ClaimResponse, int) {
	body, _ := json.Marshal(h.claim)
	backoff := h.opts.minBackoff
	for attempt := 1; ; attempt++ {
		resp, status, err := h.postClaim(ctx, body)
		switch {
		case err == nil && status == http.StatusOK:
			if _, addrErr := wire.NormalizeAddress(resp.ControlURL); addrErr != nil {
				h.printf("kandev: refusing an insecure control address %q\n", resp.ControlURL)
				return resp, 1
			}
			return resp, claimAccepted
		case status >= 300 && status < 400:
			h.printf("kandev: the server answered with a redirect (HTTP %d). Enrollment does not follow redirects; check the link address.\n", status)
			return resp, 1
		case status == http.StatusUnauthorized:
			h.printf("kandev: enrollment was rejected. Check the secret, or ask for a new link.\n")
			return resp, claimRefused
		case status == http.StatusTooManyRequests:
			h.printf("kandev: too many rejected attempts. Wait a minute, then try again.\n")
			return resp, claimRefused
		case status == http.StatusConflict || (status >= 400 && status < 500):
			h.printf("kandev: the claim could not be recorded (HTTP %d). Run the command again.\n", status)
			return resp, 1
		}
		if attempt == claimAttempts || !sleepContext(ctx, jitter(backoff)) {
			h.printf("kandev: could not reach %s: %v\n", h.pairingURL, err)
			return resp, 1
		}
		backoff = min(backoff*2, h.opts.maxBackoff)
	}
}

func (h *helperSession) postClaim(ctx context.Context, body []byte) (wire.ClaimResponse, int, error) {
	var out wire.ClaimResponse
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.pairingURL+wire.ClaimPath, bytes.NewReader(body))
	if err != nil {
		return out, 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "kandev-agentctl/"+helperVersion())
	resp, err := claimClient.Do(req)
	if err != nil {
		return out, 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return out, resp.StatusCode, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	err = json.NewDecoder(io.LimitReader(resp.Body, 16*1024)).Decode(&out)
	return out, resp.StatusCode, err
}

// controlLoop keeps the outbound connection alive until the person exits the
// helper or Kandev ends the registration.
func (h *helperSession) controlLoop(ctx context.Context, claim wire.ClaimResponse) int {
	backoff := h.opts.minBackoff
	for {
		connected, code, final := h.runControlSession(ctx, claim)
		if final {
			return code
		}
		if ctx.Err() != nil {
			return 0
		}
		if connected {
			backoff = h.opts.minBackoff
		}
		h.printf("Connection lost. Reconnecting...\n")
		h.lastState = ""
		if !sleepContext(ctx, jitter(backoff)) {
			return 0
		}
		backoff = min(backoff*2, h.opts.maxBackoff)
	}
}

// runControlSession runs one connection. It reports whether the handshake
// succeeded, and an exit code when the helper must stop.
func (h *helperSession) runControlSession(ctx context.Context, claim wire.ClaimResponse) (bool, int, bool) {
	conn, err := h.dialControl(ctx, claim)
	if err != nil {
		return false, 0, ctx.Err() != nil
	}
	defer func() { _ = conn.Close() }()
	done := make(chan struct{})
	defer close(done)
	frames := make(chan wire.Frame)
	readErr := make(chan error, 1)
	go h.readFrames(conn, frames, readErr, done)
	heartbeat := time.NewTicker(h.opts.heartbeat)
	defer heartbeat.Stop()
	for {
		select {
		case <-ctx.Done():
			h.sayGoodbye(conn)
			return true, 0, true
		case <-heartbeat.C:
			_ = conn.SetWriteDeadline(time.Now().Add(controlWriteTimeout))
			if conn.WriteJSON(wire.Frame{Type: wire.FrameHeartbeat}) != nil {
				return true, 0, false
			}
		case frame := <-frames:
			if code, final := h.handleFrame(frame); final {
				return true, code, true
			}
		case err := <-readErr:
			return h.connectionClosed(err)
		}
	}
}

// readFrames delivers frames until the connection fails or the session ends.
// The server answers every heartbeat, so silence past the liveness timeout
// means the connection is half-open.
func (h *helperSession) readFrames(conn *websocket.Conn, frames chan<- wire.Frame, readErr chan<- error, done <-chan struct{}) {
	for {
		_ = conn.SetReadDeadline(time.Now().Add(h.opts.liveness))
		var frame wire.Frame
		if err := conn.ReadJSON(&frame); err != nil {
			readErr <- err
			return
		}
		select {
		case frames <- frame:
		case <-done:
			return
		}
	}
}

// connectionClosed stops the helper for a rejection or a replacement, and
// reconnects after any other close.
func (h *helperSession) connectionClosed(err error) (bool, int, bool) {
	var closeErr *websocket.CloseError
	if errors.As(err, &closeErr) {
		switch closeErr.Code {
		case wire.CloseRejected:
			h.printf("Kandev no longer accepts this machine. Exiting.\n")
			return true, exitTerminalState, true
		case wire.CloseReplaced:
			h.printf("Another connection for this machine took over. Exiting.\n")
			return true, 1, true
		}
	}
	return true, 0, false
}

func (h *helperSession) dialControl(ctx context.Context, claim wire.ClaimResponse) (*websocket.Conn, error) {
	dialCtx, cancel := context.WithTimeout(ctx, controlDialTimeout)
	defer cancel()
	url := "ws" + strings.TrimPrefix(claim.ControlURL, "http") + wire.ConnectPath
	conn, _, err := websocket.DefaultDialer.DialContext(dialCtx, url, http.Header{"User-Agent": {"kandev-agentctl/" + helperVersion()}})
	if err != nil {
		return nil, err
	}
	_ = conn.SetReadDeadline(time.Now().Add(controlDialTimeout))
	var challenge wire.Frame
	if err = conn.ReadJSON(&challenge); err != nil || challenge.Type != wire.FrameChallenge {
		_ = conn.Close()
		return nil, errors.New("missing challenge")
	}
	nonce, err := base64.RawURLEncoding.DecodeString(challenge.Nonce)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	hello := wire.Frame{Type: wire.FrameHello, MachineID: claim.MachineID, Signature: wire.SignHello(h.private, nonce, claim.MachineID, claim.ControlURL)}
	_ = conn.SetWriteDeadline(time.Now().Add(controlWriteTimeout))
	if err = conn.WriteJSON(hello); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return conn, nil
}

func (h *helperSession) handleFrame(frame wire.Frame) (int, bool) {
	if frame.Type != wire.FrameState || frame.State == h.lastState {
		return 0, false
	}
	h.lastState = frame.State
	switch {
	case frame.State == wire.StatePending:
		public, _ := wire.DecodePublicKey(h.claim.PublicKey)
		h.printf("Waiting for approval in Kandev. Fingerprint: %s\n", wire.Fingerprint(public))
	case frame.State == wire.StateOnline:
		h.printf("Connected to %s. Press Ctrl+C to disconnect.\n", h.pairingURL)
	case wire.IsTerminalState(frame.State):
		h.printf("Kandev reports this machine as %s. Exiting.\n", frame.State)
		return exitTerminalState, true
	}
	return 0, false
}

func (h *helperSession) sayGoodbye(conn *websocket.Conn) {
	_ = conn.SetWriteDeadline(time.Now().Add(controlWriteTimeout))
	_ = conn.WriteJSON(wire.Frame{Type: wire.FrameGoodbye})
	_ = conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
	h.printf("Disconnected. This machine's access has ended.\n")
}

func sleepContext(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

// jitter returns a full-jitter delay in [0, d].
func jitter(d time.Duration) time.Duration {
	if d <= 0 {
		return 0
	}
	n, err := rand.Int(rand.Reader, big.NewInt(int64(d)+1))
	if err != nil {
		return d
	}
	return time.Duration(n.Int64())
}

func hostname() string {
	name, err := os.Hostname()
	if err != nil {
		return unknownValue
	}
	return name
}

func localUser() string {
	if u, err := user.Current(); err == nil && u.Username != "" {
		return u.Username
	}
	return unknownValue
}

func workingDir() string {
	dir, err := os.Getwd()
	if err != nil {
		return unknownValue
	}
	return dir
}

func helperVersion() string {
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}
	return unknownValue
}
