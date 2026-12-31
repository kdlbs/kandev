package lifecycle

import (
	"bytes"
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
}

func (e *spriteCommandHTTPStatusError) Error() string {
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
		return &spriteCommandHTTPStatusError{statusCode: apiErr.StatusCode}
	}
	var exitErr *sprites.ExitError
	if errors.As(err, &exitErr) {
		return &spriteCommandExitError{status: exitErr.Code}
	}
	var apiV2Err *spritesv2.Error
	if errors.As(err, &apiV2Err) && apiV2Err.StatusCode > 0 {
		return &spriteCommandHTTPStatusError{statusCode: apiV2Err.StatusCode}
	}
	var exitV2Err *spritesv2.ExitError
	if errors.As(err, &exitV2Err) {
		return &spriteCommandExitError{status: exitV2Err.Code}
	}
	return fmt.Errorf("sprite command failed")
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
	out, err := sprite.CommandContext(ctx, name, args...).Output()
	return out, safeSpriteCommandError(err)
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
	out, err := cmd.Output()
	return out, safeSpriteCommandError(err)
}

func (r *SpritesExecutor) runSpriteCommandCombinedEnv(
	ctx context.Context,
	token string,
	sprite *sprites.Sprite,
	backend spriteBackend,
	name string,
	env []string,
	args ...string,
) ([]byte, error) {
	if backend == spriteBackendV2 {
		cmd := r.newSpritesV2Client(token).Sprites.Exec.Command(sprite.Name(), name, args...)
		cmd.Env = env
		out, err := cmd.CombinedOutput(ctx, 10*time.Minute)
		return out, safeSpriteCommandError(err)
	}
	if backend != spriteBackendV1 {
		return nil, fmt.Errorf("sprite backend identity is required for command transport")
	}
	cmd := sprite.CommandContext(ctx, name, args...)
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	return out, safeSpriteCommandError(err)
}

func (r *SpritesExecutor) runSpriteCommandCombinedEnvStreaming(
	ctx context.Context,
	token string,
	sprite *sprites.Sprite,
	backend spriteBackend,
	req *ExecutorCreateRequest,
	onOutput func(string),
	name string,
	env []string,
	args ...string,
) ([]byte, error) {
	output := &spritePrepareOutputStream{req: req, onOutput: onOutput}
	switch backend {
	case spriteBackendV2:
		cmd := r.newSpritesV2Client(token).Sprites.Exec.Command(sprite.Name(), name, args...)
		cmd.Env = env
		cmd.Stdout, cmd.Stderr = output, output
		return outputAfterRun(output, cmd.RunStreaming(ctx))
	case spriteBackendV1:
		cmd := sprite.CommandContext(ctx, name, args...)
		cmd.Env = env
		cmd.Stdout, cmd.Stderr = output, output
		return outputAfterRun(output, cmd.Run())
	default:
		return nil, fmt.Errorf("sprite backend identity is required for command transport")
	}
}

func outputAfterRun(output *spritePrepareOutputStream, err error) ([]byte, error) {
	if err != nil {
		return output.Bytes(), safeSpriteCommandError(err)
	}
	return output.Bytes(), nil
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
	if backend != spriteBackendV1 && backend != spriteBackendV2 {
		return fmt.Errorf("sprite backend identity is required for file transfer")
	}
	if err := validateSpriteTransferPath(allowedRoot, destination); err != nil {
		return err
	}
	backoff := 700 * time.Millisecond
	for attempt := 1; attempt <= spriteUploadMaxRetries+1; attempt++ {
		attemptCtx, cancel := context.WithTimeout(ctx, spriteUploadAttemptTimeout)
		err := r.writeSpriteFileOnce(attemptCtx, token, sprite, backend, allowedRoot, destination, data, mode)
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
	data []byte,
	mode os.FileMode,
) error {
	tempPath, err := spriteUploadTempPath(destination)
	if err != nil {
		return err
	}
	if err := validateSpriteTransferPath(allowedRoot, tempPath); err != nil {
		return err
	}
	digest := sha256.Sum256(data)
	args := []string{
		allowedRoot,
		destination,
		tempPath,
		strconv.Itoa(len(data)),
		hex.EncodeToString(digest[:]),
		strconv.FormatUint(uint64(mode.Perm()), 8),
		"current",
	}
	cleanupArgs := []string{allowedRoot, tempPath}
	if backend == spriteBackendV1 && destination == "/usr/local/bin/agentctl" {
		args = append(args, "controller")
		cleanupArgs = append(cleanupArgs, "controller")
	}
	var transferErr error
	if backend == spriteBackendV1 {
		uploadSprite := r.newSpritesUploadClient(token).Sprite(sprite.Name())
		transferErr = uploadSprite.Filesystem().WriteFileContext(ctx, tempPath, data, 0o600)
		if transferErr == nil {
			_, transferErr = r.runSpriteCommand(ctx, token, sprite, backend, spritePromoteScript(), args, nil)
		}
	} else {
		_, transferErr = r.runSpriteCommand(ctx, token, sprite, backend, spriteUploadScript(), args, bytes.NewReader(data))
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
trap 'rm -f -- "$temp"' EXIT HUP INT TERM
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
  trap 'rm -f -- "$source" "$stage/agentctl"; rmdir -- "$stage"' EXIT HUP INT TERM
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
	return `[ -f "$temp" ] && [ ! -L "$temp" ] || exit 35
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
    rm -f -- "$stage/agentctl"
    rmdir -- "$stage"
  fi
fi
if [ -L "$temp" ]; then exit 32; fi
if [ -e "$temp" ]; then rm -f -- "$temp"; fi
[ ! -e "$temp" ] && [ ! -L "$temp" ]`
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
for utility in cat chmod mv rm sha256sum stat tr wc; do command -v "$utility" >/dev/null 2>&1; done
printf '%s\n' "$home"`
}
