package lifecycle

import (
	"bytes"
	"compress/gzip"
	"context"
	cryptorand "crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math/rand"
	"net"
	"os"
	"path"
	"strconv"
	"strings"
	"syscall"
	"time"

	sprites "github.com/superfly/sprites-go"
	spritesv2 "github.com/superfly/sprites-go/v2"
	"go.uber.org/zap"
)

const (
	spriteTransferGate    = "kandev-sprite-transfer-v1"
	spriteTransferCleanup = 20 * time.Second
)

type spriteCommandExitError struct {
	status int
}

type spriteTransferCleanupError struct {
	transfer error
	cleanup  error
}

type spriteCommandTransportError struct {
	reason string
}

func (e *spriteTransferCleanupError) Error() string {
	return fmt.Sprintf("sprite transfer failed (%v); temporary data cleanup failed (%v)", e.transfer, e.cleanup)
}

type spriteCommandHTTPStatusError struct {
	statusCode int
	errorCode  string
	requestID  string
}

func (e *spriteCommandHTTPStatusError) Error() string {
	if e.errorCode != "" {
		return fmt.Sprintf("sprite command transport failed with HTTP %d (%s)", e.statusCode, e.errorCode)
	}
	return fmt.Sprintf("sprite command transport failed with HTTP %d", e.statusCode)
}

func (e *spriteCommandTransportError) Error() string {
	return e.reason
}

func (e *spriteCommandExitError) Error() string {
	return fmt.Sprintf("Sprite command exited with status %d", e.status)
}

func validateSpriteAuthHome(home string) error {
	if strings.ContainsAny(home, "\x00\r\n\\") || !path.IsAbs(home) || path.Clean(home) != home ||
		home == "/" || home == spritesWorkspacePath || strings.HasPrefix(home, spritesWorkspacePath+"/") {
		return fmt.Errorf("sprite credential home must be a clean private absolute path")
	}
	return nil
}

func validateSpriteTransferPath(root, destination string) error {
	if strings.ContainsAny(root+destination, "\x00\r\n\\") || !path.IsAbs(root) || !path.IsAbs(destination) ||
		path.Clean(root) != root || path.Clean(destination) != destination || root == "/" {
		return fmt.Errorf("sprite transfer path is invalid")
	}
	if destination == root || !strings.HasPrefix(destination, root+"/") {
		return fmt.Errorf("sprite transfer destination escapes its allowed directory")
	}
	return nil
}

func spriteUploadTempPath(destination string) (string, error) {
	var nonce [16]byte
	if _, err := cryptorand.Read(nonce[:]); err != nil {
		return "", fmt.Errorf("create Sprite transfer identity: %w", err)
	}
	return path.Join(path.Dir(destination), ".kandev-upload-"+hex.EncodeToString(nonce[:])), nil
}

func spritePrivilegedShell() string {
	return `IFS= read -r gate || exit 80
[ "$gate" = "$1" ] || exit 81
shift
script=$1
shift
case "${1:-}" in
  /usr/local/bin|/usr/local/libexec|/root|/root/*)
    if [ "$(id -u)" -ne 0 ]; then exec sudo -n sh -c "$script" sh "$@"; fi ;;
esac
exec sh -c "$script" sh "$@"`
}

func (r *SpritesExecutor) runSpriteCommand(
	ctx context.Context,
	token string,
	sprite *sprites.Sprite,
	backend spriteBackend,
	script string,
	args []string,
	stdin io.Reader,
) ([]byte, error) {
	commandArgs := []string{"-c", spritePrivilegedShell(), "sh", spriteTransferGate, script}
	commandArgs = append(commandArgs, args...)
	if backend == spriteBackendV2 {
		input := io.Reader(strings.NewReader(spriteTransferGate + "\n"))
		if stdin != nil {
			input = io.MultiReader(input, stdin)
		}
		cmd := r.newSpritesV2Client(token).Sprites.Exec.Command(sprite.Name(), "sh", commandArgs...)
		cmd.Stdin = input
		var stdout bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = io.Discard
		if err := cmd.RunStreaming(ctx); err != nil {
			return nil, safeSpriteCommandError(err)
		}
		return stdout.Bytes(), nil
	}
	if backend != spriteBackendV1 {
		return nil, fmt.Errorf("sprite backend identity is required for command transport")
	}
	cmdCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := sprite.CommandContext(cmdCtx, "sh", commandArgs...)
	cmd.Stderr = io.Discard
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	input, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("prepare Sprite command input")
	}
	if err := cmd.Start(); err != nil {
		_ = input.Close()
		return nil, safeSpriteCommandError(err)
	}
	_, err = io.WriteString(input, spriteTransferGate+"\n")
	if err == nil && stdin != nil {
		_, err = io.Copy(input, stdin)
	}
	closeErr := input.Close()
	if err != nil {
		cancel()
		_ = cmd.Wait()
		return nil, safeSpriteCommandError(err)
	}
	if closeErr != nil {
		cancel()
		_ = cmd.Wait()
		return nil, safeSpriteCommandError(closeErr)
	}
	if err := cmd.Wait(); err != nil {
		return nil, safeSpriteCommandError(err)
	}
	return stdout.Bytes(), nil
}

func safeSpriteCommandError(err error) error {
	if err == nil {
		return nil
	}
	var scriptNotStarted *scriptNeverStartedError
	if errors.As(err, &scriptNotStarted) && scriptNotStarted != nil {
		return scriptNotStarted
	}
	if errors.Is(err, context.Canceled) {
		return context.Canceled
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return context.DeadlineExceeded
	}
	var statusErr *spriteCommandHTTPStatusError
	if errors.As(err, &statusErr) && statusErr != nil && statusErr.statusCode > 0 {
		return statusErr
	}
	var cleanupErr *spriteTransferCleanupError
	if errors.As(err, &cleanupErr) && cleanupErr != nil {
		return cleanupErr
	}
	var transportErr *spriteCommandTransportError
	if errors.As(err, &transportErr) && transportErr != nil {
		return transportErr
	}
	var networkErr net.Error
	if errors.As(err, &networkErr) && networkErr.Timeout() {
		return &spriteCommandTransportError{reason: "Sprite transfer timed out"}
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, net.ErrClosed) ||
		errors.Is(err, syscall.ECONNRESET) ||
		errors.Is(err, syscall.ECONNABORTED) || errors.Is(err, syscall.EPIPE) || errors.Is(err, syscall.ECONNREFUSED) {
		return &spriteCommandTransportError{reason: "Sprite connection was interrupted"}
	}
	var commandExitErr *spriteCommandExitError
	if errors.As(err, &commandExitErr) && commandExitErr != nil {
		return commandExitErr
	}
	var apiErr *sprites.APIError
	if errors.As(err, &apiErr) && apiErr.StatusCode > 0 {
		return newSpriteCommandHTTPStatusError(apiErr.StatusCode, apiErr.ErrorCode, apiErr.RequestID)
	}
	var exitErr *sprites.ExitError
	if errors.As(err, &exitErr) {
		return &spriteCommandExitError{status: exitErr.Code}
	}
	var apiV2Err *spritesv2.Error
	if errors.As(err, &apiV2Err) && apiV2Err.StatusCode > 0 {
		return newSpriteCommandHTTPStatusError(apiV2Err.StatusCode, apiV2Err.Code, apiV2Err.RequestID)
	}
	var exitV2Err *spritesv2.ExitError
	if errors.As(err, &exitV2Err) {
		return &spriteCommandExitError{status: exitV2Err.Code}
	}
	return fmt.Errorf("sprite command failed")
}

func newSpriteCommandHTTPStatusError(statusCode int, errorCode, requestID string) *spriteCommandHTTPStatusError {
	return &spriteCommandHTTPStatusError{
		statusCode: statusCode,
		errorCode:  safeSpriteProviderErrorCode(errorCode),
		requestID:  safeSpriteProviderRequestID(requestID),
	}
}

func safeSpriteProviderErrorCode(value string) string {
	if len(value) == 0 || len(value) > 64 || value[0] < 'a' || value[0] > 'z' {
		return ""
	}
	for i := 1; i < len(value); i++ {
		char := value[i]
		if (char < 'a' || char > 'z') && (char < '0' || char > '9') && char != '_' {
			return ""
		}
	}
	return value
}

func safeSpriteProviderRequestID(value string) string {
	if len(value) == 0 || len(value) > 128 {
		return ""
	}
	for i := range value {
		char := value[i]
		if (char < 'a' || char > 'z') && (char < 'A' || char > 'Z') &&
			(char < '0' || char > '9') && char != '-' && char != '_' && char != '.' && char != ':' {
			return ""
		}
	}
	return value
}

func (r *SpritesExecutor) runSpriteCommandOutput(
	ctx context.Context,
	token string,
	sprite *sprites.Sprite,
	backend spriteBackend,
	name string,
	args ...string,
) ([]byte, error) {
	if backend == spriteBackendV2 {
		cmd := r.newSpritesV2Client(token).Sprites.Exec.Command(sprite.Name(), name, args...)
		out, err := cmd.Output(ctx, 10*time.Minute)
		return out, safeSpriteCommandError(err)
	}
	if backend != spriteBackendV1 {
		return nil, fmt.Errorf("sprite backend identity is required for command transport")
	}
	return captureSpriteV1Output(sprite.CommandContext(ctx, name, args...), false)
}

func (r *SpritesExecutor) runSpriteCommandInput(
	ctx context.Context,
	token string,
	sprite *sprites.Sprite,
	backend spriteBackend,
	name string,
	stdin io.Reader,
	args ...string,
) ([]byte, error) {
	if backend == spriteBackendV2 {
		cmd := r.newSpritesV2Client(token).Sprites.Exec.Command(sprite.Name(), name, args...)
		cmd.Stdin = stdin
		var stdout bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = io.Discard
		if err := cmd.RunStreaming(ctx); err != nil {
			return stdout.Bytes(), safeSpriteCommandError(err)
		}
		return stdout.Bytes(), nil
	}
	if backend != spriteBackendV1 {
		return nil, fmt.Errorf("sprite backend identity is required for command transport")
	}
	cmd := sprite.CommandContext(ctx, name, args...)
	cmd.Stdin = stdin
	return captureSpriteV1Output(cmd, false)
}

func (r *SpritesExecutor) runSpriteCommandCombined(
	ctx context.Context,
	token string,
	sprite *sprites.Sprite,
	backend spriteBackend,
	name string,
	args ...string,
) ([]byte, error) {
	if backend == spriteBackendV2 {
		cmd := r.newSpritesV2Client(token).Sprites.Exec.Command(sprite.Name(), name, args...)
		out, err := cmd.CombinedOutput(ctx, 10*time.Minute)
		return out, safeSpriteCommandError(err)
	}
	if backend != spriteBackendV1 {
		return nil, fmt.Errorf("sprite backend identity is required for command transport")
	}
	cmd := sprite.CommandContext(ctx, name, args...)
	return captureSpriteV1Output(cmd, true)
}

// The SDK can return on cancellation while the transport is still writing output.
func captureSpriteV1Output(cmd *sprites.Cmd, combined bool) ([]byte, error) {
	var output syncBuffer
	cmd.Stdout = &output
	if combined {
		cmd.Stderr = &output
	}
	err := cmd.Run()
	return output.Bytes(), safeSpriteCommandError(err)
}

func (r *SpritesExecutor) runSpriteCommandCombinedStreaming(
	ctx context.Context,
	token string,
	sprite *sprites.Sprite,
	backend spriteBackend,
	req *ExecutorCreateRequest,
	onOutput func(string),
	name string,
	args ...string,
) ([]byte, error) {
	output := &spritePrepareOutputStream{req: req, onOutput: onOutput}
	var runErr error
	switch backend {
	case spriteBackendV2:
		cmd := r.newSpritesV2Client(token).Sprites.Exec.Command(sprite.Name(), name, args...)
		cmd.Stdout, cmd.Stderr = output, output
		runErr = cmd.RunStreaming(ctx)
	case spriteBackendV1:
		cmd := sprite.CommandContext(ctx, name, args...)
		cmd.Stdout, cmd.Stderr = output, output
		runErr = cmd.Run()
	default:
		return nil, fmt.Errorf("sprite backend identity is required for command transport")
	}
	if runErr == nil {
		return output.Bytes(), nil
	}
	safeErr := safeSpriteCommandError(runErr)
	r.logSpriteCommandHTTPError(safeErr)
	return output.Bytes(), safeErr
}

func (r *SpritesExecutor) logSpriteCommandHTTPError(err error) {
	if r == nil || r.logger == nil {
		return
	}
	var statusErr *spriteCommandHTTPStatusError
	if !errors.As(err, &statusErr) || statusErr == nil {
		return
	}
	r.logger.Warn("Sprite command was rejected by the API",
		zap.Int("status_code", statusErr.statusCode),
		zap.String("error_code", statusErr.errorCode),
		zap.String("request_id", statusErr.requestID))
}

func outputAfterRun(output *spritePrepareOutputStream, err error) ([]byte, error) {
	if err != nil {
		return output.Bytes(), safeSpriteCommandError(err)
	}
	return output.Bytes(), nil
}

func (r *SpritesExecutor) runSpriteLauncher(
	ctx context.Context,
	token string,
	sprite *sprites.Sprite,
	backend spriteBackend,
	req *ExecutorCreateRequest,
	env []string,
	command []string,
	onOutput func(string),
) ([]byte, error) {
	launcherPath, err := spriteLauncherPath()
	if err != nil {
		return nil, &scriptNeverStartedError{cause: err}
	}
	contents, invalidNames := spriteLauncherContents(env, command)
	for _, name := range invalidNames {
		warning := fmt.Sprintf("Warning: environment variable %q was skipped because its name cannot be exported", name)
		if onOutput != nil {
			onOutput(warning)
		} else if r.logger != nil {
			r.logger.Warn("invalid Sprite launcher environment variable", zap.String("name", name))
		}
	}
	if err := r.writeFileWithRetry(ctx, token, sprite, backend, "/tmp", launcherPath, contents, 0o600); err != nil {
		return nil, &scriptNeverStartedError{cause: err}
	}

	output, runErr := r.runSpriteCommandCombinedStreaming(ctx, token, sprite, backend, req, onOutput, "sh", launcherPath)
	if runErr != nil {
		if _, started := scriptCommandExitStatus(runErr); !started {
			cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), spriteTransferCleanup)
			_, cleanupErr := r.runSpriteCommandOutput(cleanupCtx, token, sprite, backend, "rm", "-f", launcherPath)
			cancel()
			if cleanupErr != nil && r.logger != nil {
				r.logger.Debug("remove unstarted Sprite launcher", zap.Error(safeSpriteCommandError(cleanupErr)))
			}
		}
	}
	return output, runErr
}

func spriteLauncherPath() (string, error) {
	var nonce [16]byte
	if _, err := cryptorand.Read(nonce[:]); err != nil {
		return "", fmt.Errorf("create Sprite launcher identity: %w", err)
	}
	return "/tmp/kandev-launcher-" + hex.EncodeToString(nonce[:]) + ".sh", nil
}

func spriteLauncherContents(env, command []string) ([]byte, []string) {
	var contents strings.Builder
	contents.WriteString("#!/bin/sh\nrm -f -- \"$0\" || exit 125\n")
	var invalidNames []string
	for _, entry := range env {
		name, value, ok := strings.Cut(entry, "=")
		if !ok {
			invalidNames = append(invalidNames, "")
			continue
		}
		if !validSpriteLauncherEnvName(name) {
			invalidNames = append(invalidNames, name)
			continue
		}
		contents.WriteString("export ")
		contents.WriteString(name)
		contents.WriteByte('=')
		contents.WriteString(shellQuote(value))
		contents.WriteByte('\n')
	}
	contents.WriteString("exec ")
	contents.WriteString(quoteShellArgs(command))
	contents.WriteByte('\n')
	return []byte(contents.String()), invalidNames
}

func validSpriteLauncherEnvName(name string) bool {
	if name == "" {
		return false
	}
	for index, char := range []byte(name) {
		if (char >= 'A' && char <= 'Z') || (char >= 'a' && char <= 'z') || char == '_' ||
			(index > 0 && char >= '0' && char <= '9') {
			continue
		}
		return false
	}
	return true
}

func (r *SpritesExecutor) writeFileWithRetry(
	ctx context.Context,
	token string,
	sprite *sprites.Sprite,
	backend spriteBackend,
	allowedRoot string,
	destination string,
	data []byte,
	mode os.FileMode,
) error {
	return r.writeFilePayloadWithRetry(ctx, token, sprite, backend, allowedRoot, destination, data, data, mode, false)
}

func (r *SpritesExecutor) writeGzipFileWithRetry(
	ctx context.Context,
	token string,
	sprite *sprites.Sprite,
	backend spriteBackend,
	allowedRoot string,
	destination string,
	data []byte,
	mode os.FileMode,
) error {
	var compressed bytes.Buffer
	writer, err := gzip.NewWriterLevel(&compressed, gzip.BestSpeed)
	if err != nil {
		return fmt.Errorf("create gzip writer for Sprite file: %w", err)
	}
	if _, err := writer.Write(data); err != nil {
		return fmt.Errorf("compress Sprite file: %w", err)
	}
	if err := writer.Close(); err != nil {
		return fmt.Errorf("finish compressed Sprite file: %w", err)
	}
	return r.writeFilePayloadWithRetry(ctx, token, sprite, backend, allowedRoot, destination, compressed.Bytes(), data, mode, true)
}

func (r *SpritesExecutor) writeFilePayloadWithRetry(
	ctx context.Context,
	token string,
	sprite *sprites.Sprite,
	backend spriteBackend,
	allowedRoot string,
	destination string,
	payload []byte,
	verifiedData []byte,
	mode os.FileMode,
	gzipEncoded bool,
) error {
	if backend != spriteBackendV1 && backend != spriteBackendV2 {
		return fmt.Errorf("sprite backend identity is required for file transfer")
	}
	if err := validateSpriteTransferPath(allowedRoot, destination); err != nil {
		return err
	}
	backoff := 700 * time.Millisecond
	for attempt := 1; attempt <= spriteUploadMaxRetries+1; attempt++ {
		attemptCtx, cancel := context.WithTimeout(ctx, spriteUploadAttemptTimeout)
		err := r.writeSpriteFileOnce(attemptCtx, token, sprite, backend, allowedRoot, destination, payload, verifiedData, mode, gzipEncoded)
		cancel()
		if err == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if attempt > spriteUploadMaxRetries || !isTransientUploadError(err) {
			return err
		}
		jitter := time.Duration(rand.Intn(300)) * time.Millisecond
		wait := backoff + jitter
		if r.logger != nil {
			r.logger.Warn("retrying Sprite file transfer after transient error",
				zap.String("path", destination), zap.Int("attempt", attempt), zap.Duration("retry_in", wait))
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
		backoff *= 2
	}
	return fmt.Errorf("sprite file transfer failed")
}

func (r *SpritesExecutor) writeSpriteFileOnce(
	ctx context.Context,
	token string,
	sprite *sprites.Sprite,
	backend spriteBackend,
	allowedRoot string,
	destination string,
	payload []byte,
	verifiedData []byte,
	mode os.FileMode,
	gzipEncoded bool,
) error {
	tempPath, err := spriteUploadTempPath(destination)
	if err != nil {
		return err
	}
	if err := validateSpriteTransferPath(allowedRoot, tempPath); err != nil {
		return err
	}
	digest := sha256.Sum256(verifiedData)
	args := []string{
		allowedRoot,
		destination,
		tempPath,
		strconv.Itoa(len(verifiedData)),
		hex.EncodeToString(digest[:]),
		strconv.FormatUint(uint64(mode.Perm()), 8),
		"current",
	}
	cleanupArgs := []string{allowedRoot, tempPath}
	if backend == spriteBackendV1 && destination == "/usr/local/bin/agentctl" {
		args = append(args, "controller")
		cleanupArgs = append(cleanupArgs, "controller")
	}
	if gzipEncoded {
		args = append(args, "gzip")
	}
	var transferErr error
	if backend == spriteBackendV1 {
		uploadSprite := r.newSpritesUploadClient(token).Sprite(sprite.Name())
		transferErr = uploadSprite.Filesystem().WriteFileContext(ctx, tempPath, payload, 0o600)
		if transferErr == nil {
			_, transferErr = r.runSpriteCommand(ctx, token, sprite, backend, spritePromoteScript(), args, nil)
		}
	} else {
		_, transferErr = r.runSpriteCommand(ctx, token, sprite, backend, spriteUploadScript(), args, bytes.NewReader(payload))
	}
	if transferErr == nil {
		return nil
	}
	cleanupCtx, cancel := context.WithTimeout(context.Background(), spriteTransferCleanup)
	defer cancel()
	if _, cleanupErr := r.runSpriteCommand(cleanupCtx, token, sprite, backend, spriteCleanupScript(), cleanupArgs, nil); cleanupErr != nil {
		return &spriteTransferCleanupError{
			transfer: safeSpriteCommandError(transferErr),
			cleanup:  safeSpriteCommandError(cleanupErr),
		}
	}
	return safeSpriteCommandError(transferErr)
}

func spriteUploadScript() string {
	return spriteTransferSetupScript() + `
umask 077
if [ -e "$temp" ] || [ -L "$temp" ]; then exit 31; fi
( set -C; : > "$temp" )
raw=$temp
decoded=$temp.decoded
decoded_created=0
cleanup_transfer() {
  rm -f -- "$raw"
  if [ "$decoded_created" = 1 ]; then rm -f -- "$decoded"; fi
}
trap cleanup_transfer EXIT HUP INT TERM
cat > "$temp"
` + spriteTransferPublishScript()
}

// Sprite 1 uploads belong to the guest. Only publish an installer-owned copy
// so a writable handle to the upload cannot modify the verified controller.
func spritePromoteScript() string {
	return spriteTransferSetupScript() + `
trap 'rm -f -- "$temp"' EXIT HUP INT TERM
if [ "${8:-}" = controller ]; then
  [ -f "$temp" ] && [ ! -L "$temp" ] || exit 35
  umask 077
  source=$temp
  stage=$source.stage
  mkdir -- "$stage"
  decoded=$stage/agentctl.decoded
  decoded_created=0
  cleanup_transfer() {
    rm -f -- "$source" "$stage/agentctl"
    if [ "$decoded_created" = 1 ]; then rm -f -- "$decoded"; fi
    rmdir -- "$stage"
  }
  trap cleanup_transfer EXIT HUP INT TERM
  temp=$stage/agentctl
  cat -- "$source" > "$temp"
fi
` + spriteTransferPublishScript()
}

func spriteTransferSetupScript() string {
	return `set -eu
root=$1
dest=$2
temp=$3
size=$4
expected=$5
mode=$6
owner=$7
if [ "$owner" = current ]; then
  case "$root" in
    /usr/local/bin|/usr/local/libexec|/root|/root/*) owner=0 ;;
    *) owner=$(id -u) ;;
  esac
fi
parent=${dest%/*}
walk_directory() {
  target=$1
  case "$target" in /*) ;; *) return 1 ;; esac
  current=/
  rest=${target#/}
  while [ -n "$rest" ]; do
    part=${rest%%/*}
    if [ "$rest" = "$part" ]; then rest=; else rest=${rest#*/}; fi
    [ -n "$part" ] && [ "$part" != . ] && [ "$part" != .. ] || return 1
    current=${current%/}/$part
    [ ! -L "$current" ] || return 1
    if [ -e "$current" ]; then [ -d "$current" ] || return 1; else mkdir -- "$current"; fi
  done
}
walk_directory "$root"
walk_directory "$parent"
case "$dest" in "$root"/*) ;; *) exit 30 ;; esac
[ ! -L "$dest" ] || exit 32
[ "${temp%/*}" = "$parent" ] || exit 33
[ "${temp##*/}" != . ] && [ "${temp##*/}" != .. ] || exit 34
`
}

func spriteTransferPublishScript() string {
	return `if [ "${8:-}" = gzip ] || [ "${9:-}" = gzip ]; then
  decoded=$temp.decoded
  [ ! -e "$decoded" ] && [ ! -L "$decoded" ] || exit 32
  ( set -C; : > "$decoded" ) || exit 31
  decoded_created=1
  if ! gzip -dc -- "$temp" > "$decoded"; then exit 35; fi
  temp=$decoded
fi
[ -f "$temp" ] && [ ! -L "$temp" ] || exit 35
actual_size=$(wc -c < "$temp" | tr -d '[:space:]')
[ "$actual_size" = "$size" ] || exit 36
actual_hash=$(sha256sum -- "$temp")
actual_hash=${actual_hash%% *}
[ "$actual_hash" = "$expected" ] || exit 37
chmod "$mode" "$temp"
[ "$(stat -c '%a' "$temp")" = "$mode" ] || exit 38
[ "$(stat -c '%u' "$temp")" = "$owner" ] || exit 39
mv -fT -- "$temp" "$dest"
`
}

func spriteCleanupScript() string {
	return `set -eu
root=$1
temp=$2
case "$temp" in "$root"/*) ;; *) exit 30 ;; esac
[ "${temp##*/}" != . ] && [ "${temp##*/}" != .. ] || exit 31
parent=${temp%/*}
walk_directory() {
  target=$1
  current=/
  rest=${target#/}
  while [ -n "$rest" ]; do
    part=${rest%%/*}
    if [ "$rest" = "$part" ]; then rest=; else rest=${rest#*/}; fi
    [ -n "$part" ] && [ "$part" != . ] && [ "$part" != .. ] || return 1
    current=${current%/}/$part
    [ ! -L "$current" ] || return 1
    [ -d "$current" ] || return 1
  done
}
walk_directory "$root"
walk_directory "$parent"
if [ "${3:-}" = controller ]; then
  stage=$temp.stage
  [ ! -L "$stage" ] || exit 32
  if [ -e "$stage" ]; then
    [ -d "$stage" ] || exit 32
    [ ! -L "$stage/agentctl" ] && [ ! -L "$stage/agentctl.decoded" ] || exit 32
    rm -f -- "$stage/agentctl" "$stage/agentctl.decoded"
    rmdir -- "$stage"
  fi
fi
for path in "$temp" "$temp.decoded"; do
  [ ! -L "$path" ] || exit 32
  if [ -e "$path" ]; then rm -f -- "$path"; fi
  [ ! -e "$path" ] && [ ! -L "$path" ] || exit 32
done`
}

func spriteReadScript() string {
	return `set -eu
root=$1
target=$2
case "$target" in "$root"/*) ;; *) exit 30 ;; esac
current=/
rest=${target#/}
while [ -n "$rest" ]; do
  part=${rest%%/*}
  if [ "$rest" = "$part" ]; then rest=; else rest=${rest#*/}; fi
  [ -n "$part" ] && [ "$part" != . ] && [ "$part" != .. ] || exit 31
  current=${current%/}/$part
  [ ! -L "$current" ] || exit 32
  if [ -n "$rest" ]; then
    [ -e "$current" ] || exit 34
    [ -d "$current" ] || exit 33
  fi
done
[ -f "$target" ] && [ ! -L "$target" ] || exit 34
cat -- "$target"`
}

func (r *SpritesExecutor) readSpriteFile(ctx context.Context, token string, sprite *sprites.Sprite, backend spriteBackend, allowedRoot, target string) ([]byte, error) {
	if backend != spriteBackendV1 && backend != spriteBackendV2 {
		return nil, fmt.Errorf("sprite backend identity is required for file transfer")
	}
	if err := validateSpriteTransferPath(allowedRoot, target); err != nil {
		return nil, err
	}
	data, err := r.runSpriteCommand(ctx, token, sprite, backend, spriteReadScript(), []string{allowedRoot, target}, nil)
	var exitErr *spriteCommandExitError
	if errors.As(err, &exitErr) && exitErr.status == 34 {
		return nil, fs.ErrNotExist
	}
	return data, err
}

func (r *SpritesExecutor) preflightSpritesNewLaunch(
	ctx context.Context,
	token string,
	sprite *sprites.Sprite,
	backend spriteBackend,
	req *ExecutorCreateRequest,
) (string, error) {
	override := getMetadataString(req.Metadata, MetadataKeyRemoteAuthHome)
	// Sprite 2 rejects empty command arguments before starting the shell.
	var args []string
	if override != "" {
		args = append(args, override)
	}
	output, err := r.runSpriteCommand(ctx, token, sprite, backend, spritePreflightScript(), args, nil)
	if err != nil {
		return "", fmt.Errorf("sprite command or required install permissions are unavailable; verify the token's exec scope and noninteractive root access")
	}
	home := strings.TrimSpace(string(output))
	if override != "" {
		home = strings.TrimSpace(override)
	}
	if err := validateSpriteAuthHome(home); err != nil {
		return "", err
	}
	return home, nil
}

//nolint:dupword // Nested shell conditions each require a closing fi.
func spritePreflightScript() string {
	return `set -eu
override=${1:-}
uid=$(id -u)
if [ "$uid" -eq 0 ]; then
  test -d /usr/local/bin && test ! -L /usr/local/bin && test -w /usr/local/bin
  test "$(stat -c '%u' /usr/local/bin)" = 0
  home=${HOME:-}
  if [ -n "$override" ]; then home=$override; fi
  test -d "$home" && test ! -L "$home" && test -w "$home"
else
  command -v sudo >/dev/null 2>&1
  sudo -n true
  sudo -n test -d /usr/local/bin
  sudo -n test ! -L /usr/local/bin
  sudo -n test -w /usr/local/bin
  test "$(sudo -n stat -c '%u' /usr/local/bin)" = 0
  home=${HOME:-}
  if [ -n "$override" ]; then home=$override; fi
  sudo -n test -d "$home"
  sudo -n test ! -L "$home"
  test -w "$home"
fi
test ! -L /workspace
if [ ! -e /workspace ]; then
  if [ "$uid" -eq 0 ]; then
    mkdir /workspace
  else
    sudo -n mkdir /workspace
    sudo -n chown "$uid:$(id -g)" /workspace
  fi
fi
test -d /workspace && test -w /workspace || exit 1
for utility in cat chmod gzip mv rm sha256sum stat tr wc; do command -v "$utility" >/dev/null 2>&1; done
printf '%s\n' "$home"`
}
