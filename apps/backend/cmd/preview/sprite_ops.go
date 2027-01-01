package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	sprites "github.com/superfly/sprites-go"
)

const (
	spriteUploadTimeout  = 10 * time.Minute // bundles can be large
	spriteStepTimeout    = 2 * time.Minute
	spriteControlRetries = 5
	spriteUploadRetries  = 3
	spriteBackoffInit    = 700 * time.Millisecond
	spriteRetryMaxDelay  = 30 * time.Second
	spriteBundlePath     = "/tmp/kandev-preview.tar.gz"
	spriteBundlePartSize = 8 * 1024 * 1024
)

const spriteBundleAssembleScript = `set -eu
export LC_ALL=C
upload_dir=$1
expected_size=$2
archive=$upload_dir/archive
uid=$(id -u)
gid=$(id -g)
part_index=0
: > "$archive"
for part in "$upload_dir"/part-*; do
  [ -e "$part" ] || { printf 'no uploaded bundle parts\n' >&2; exit 1; }
  [ ! -L "$part" ] || { printf 'uploaded part %s is a link\n' "$part_index" >&2; exit 1; }
  [ -f "$part" ] || { printf 'uploaded part %s is not a regular file\n' "$part_index" >&2; exit 1; }
  expected_part=$(printf '%s/part-%08d' "$upload_dir" "$part_index")
  [ "$part" = "$expected_part" ] || { printf 'unexpected uploaded part %s\n' "$part_index" >&2; exit 1; }
  if [ ! -r "$part" ]; then
    sudo -n chown --no-dereference "$uid:$gid" -- "$part" || {
      printf 'could not restore access to uploaded part %s\n' "$part_index" >&2
      exit 1
    }
  fi
  [ -r "$part" ] || { printf 'uploaded part %s remains unreadable\n' "$part_index" >&2; exit 1; }
  cat -- "$part" >> "$archive"
  part_index=$((part_index + 1))
done
if [ "$part_index" -eq 0 ]; then
  printf 'no uploaded bundle parts\n' >&2
  exit 1
fi
received=$(wc -c < "$archive")
if [ "$received" -ne "$expected_size" ]; then
  printf 'expected %s bytes, received %s\n' "$expected_size" "$received" >&2
  exit 1
fi
if [ -e "$3" ] || [ -L "$3" ]; then
  printf 'pending bundle path already exists\n' >&2
  exit 1
fi
chmod 600 "$archive"
mv -- "$archive" "$3"`

func newSpriteClient(token string) *sprites.Client {
	return sprites.New(token)
}

// getOrCreateSprite returns an existing sprite or creates a new one.
// Cold/sleeping sprites wake automatically when commands are issued.
func getOrCreateSprite(ctx context.Context, client *sprites.Client, name string) (*sprites.Sprite, error) {
	var lastErr error
	for attempt := 1; attempt <= spriteControlRetries; attempt++ {
		stepCtx, cancel := context.WithTimeout(ctx, spriteStepTimeout)
		sprite, err := client.GetSprite(stepCtx, name)
		cancel()
		if err == nil {
			return sprite, nil
		}

		if isSpriteNotFound(err) {
			createCtx, createCancel := context.WithTimeout(ctx, spriteStepTimeout)
			sprite, err = client.CreateSprite(createCtx, name, nil)
			createCancel()
			if err == nil {
				return sprite, nil
			}
			lastErr = fmt.Errorf("create sprite: %w", err)
		} else {
			lastErr = fmt.Errorf("get sprite: %w", err)
		}

		if !isTransientSpriteError(lastErr) || attempt == spriteControlRetries {
			return nil, lastErr
		}
		if err := waitForSpriteRetry(ctx, "get/create sprite", attempt, lastErr); err != nil {
			return nil, err
		}
	}
	return nil, lastErr
}

func isSpriteNotFound(err error) bool {
	// The SDK returns a plain fmt.Errorf("sprite not found: %s") for 404s —
	// no typed error is available, so we check the message string.
	return strings.Contains(err.Error(), "not found")
}

func isTransientSpriteError(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}

	var networkErr net.Error
	if errors.As(err, &networkErr) && networkErr.Timeout() {
		return true
	}
	// Temporary is deprecated on net.Error, but older transports still expose
	// it. Keep compatibility through a local interface without calling the
	// deprecated method on net.Error directly.
	var temporaryErr interface{ Temporary() bool }
	if errors.As(err, &temporaryErr) && temporaryErr.Temporary() {
		return true
	}

	var apiErr *sprites.APIError
	if errors.As(err, &apiErr) {
		return apiErr.StatusCode == 429 || apiErr.StatusCode >= 500
	}
	return false
}

func waitForSpriteRetry(ctx context.Context, operation string, attempt int, err error) error {
	delay := spriteRetryDelay(attempt, err)

	fmt.Fprintf(os.Stderr, "  %s attempt %d failed (%v), retrying in %v...\n", operation, attempt, err, delay)
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(delay):
		return nil
	}
}

func spriteRetryDelay(attempt int, err error) time.Duration {
	delay := spriteBackoffInit * time.Duration(1<<(attempt-1))
	if delay > spriteRetryMaxDelay {
		delay = spriteRetryMaxDelay
	}
	var apiErr *sprites.APIError
	if errors.As(err, &apiErr) && apiErr.GetRetryAfterSeconds() > 0 {
		retryAfterSeconds := apiErr.GetRetryAfterSeconds()
		maxRetryAfterSeconds := int(spriteRetryMaxDelay / time.Second)
		if retryAfterSeconds > maxRetryAfterSeconds {
			retryAfterSeconds = maxRetryAfterSeconds
		}
		delay = time.Duration(retryAfterSeconds) * time.Second
	}
	return delay
}

func retrySpriteControl(ctx context.Context, operation string, action func(context.Context) error) error {
	for attempt := 1; ; attempt++ {
		stepCtx, cancel := context.WithTimeout(ctx, spriteStepTimeout)
		err := action(stepCtx)
		cancel()
		if err == nil {
			return nil
		}
		if !isTransientSpriteError(err) || attempt >= spriteControlRetries {
			return err
		}
		if err := waitForSpriteRetry(ctx, operation, attempt, err); err != nil {
			return err
		}
	}
}

// uploadBundle keeps each Filesystem API request below the archive's full size.
func uploadBundle(ctx context.Context, sprite *sprites.Sprite, tarPath string) (string, error) {
	bundle, err := os.Open(tarPath)
	if err != nil {
		return "", fmt.Errorf("open bundle: %w", err)
	}
	defer func() { _ = bundle.Close() }()
	info, err := bundle.Stat()
	if err != nil {
		return "", fmt.Errorf("stat bundle: %w", err)
	}

	uploadCtx, cancel := context.WithTimeout(ctx, spriteUploadTimeout)
	defer cancel()

	backoff := spriteBackoffInit
	var lastErr error
	for attempt := 1; attempt <= spriteUploadRetries; attempt++ {
		pendingBundle := spriteBundlePath + ".pending-" + uuid.NewString()
		err := uploadSpriteBundleAttempt(uploadCtx, sprite, io.NewSectionReader(bundle, 0, info.Size()), info.Size(), pendingBundle)
		if err == nil {
			return pendingBundle, nil
		}
		lastErr = err
		if attempt == spriteUploadRetries || uploadCtx.Err() != nil {
			break
		}
		fmt.Fprintf(os.Stderr, "  upload attempt %d failed (%v), retrying in %v...\n", attempt, err, backoff)
		select {
		case <-uploadCtx.Done():
			return "", uploadCtx.Err()
		case <-time.After(backoff):
		}
		backoff *= 2
	}
	return "", fmt.Errorf("upload bundle after %d attempts: %w", spriteUploadRetries, lastErr)
}

func uploadSpriteBundleAttempt(ctx context.Context, sprite *sprites.Sprite, bundle io.Reader, size int64, pendingBundle string) error {
	staging := pendingBundle + ".upload"
	err := withSpriteUploadStaging(
		ctx,
		staging,
		func(createCtx context.Context, path string, mode fs.FileMode) error {
			cmd := sprite.CommandContext(createCtx, "mkdir", "-m", fmt.Sprintf("%04o", mode.Perm()), "--", path)
			return cmd.Run()
		},
		func(uploadCtx context.Context, path string) error {
			if err := uploadSpriteBundleParts(uploadCtx, bundle, path, sprite.Filesystem().WriteFileContext); err != nil {
				return err
			}
			cmd := sprite.CommandContext(uploadCtx, "sh", "-c", spriteBundleAssembleScript, "assemble", path, strconv.FormatInt(size, 10), pendingBundle)
			if output, err := cmd.CombinedOutput(); err != nil {
				return fmt.Errorf("assemble preview bundle: %w: %s", err, strings.TrimSpace(string(output)))
			}
			return nil
		},
		func(cleanupCtx context.Context, path string) error {
			return sprite.CommandContext(cleanupCtx, "rm", "-rf", "--", path).Run()
		},
	)
	if err == nil {
		return nil
	}
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer cancel()
	if cleanupErr := sprite.CommandContext(cleanupCtx, "rm", "-f", "--", pendingBundle).Run(); cleanupErr != nil {
		err = errors.Join(err, fmt.Errorf("clean staged preview bundle: %w", cleanupErr))
	}
	return err
}

func withSpriteUploadStaging(ctx context.Context, staging string, create func(context.Context, string, fs.FileMode) error, upload func(context.Context, string) error, cleanup func(context.Context, string) error) (attemptErr error) {
	if err := create(ctx, staging, 0o700); err != nil {
		return fmt.Errorf("create preview upload staging: %w", err)
	}
	defer func() {
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
		defer cancel()
		if err := cleanup(cleanupCtx, staging); err != nil {
			attemptErr = errors.Join(attemptErr, fmt.Errorf("clean preview upload staging: %w", err))
		}
	}()
	return upload(ctx, staging)
}

func uploadSpriteBundleParts(ctx context.Context, bundle io.Reader, staging string, write func(context.Context, string, []byte, fs.FileMode) error) error {
	buffer := make([]byte, spriteBundlePartSize)
	for index := 0; ; index++ {
		size, err := io.ReadFull(bundle, buffer)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
			return fmt.Errorf("read preview bundle part: %w", err)
		}
		name := path.Join(staging, fmt.Sprintf("part-%08d", index))
		if err := write(ctx, name, buffer[:size], 0o600); err != nil {
			return fmt.Errorf("upload preview bundle part: %w", err)
		}
	}
}

// extractBundle extracts the bundle tarball and writes the startup script.
func extractBundle(ctx context.Context, sprite *sprites.Sprite, port int, previewOrigin, bundlePath string) error {
	script := buildExtractScript(port, previewOrigin)
	stepCtx, cancel := context.WithTimeout(ctx, spriteStepTimeout)
	defer cancel()

	if err := uploadSpriteBundleAttempt(stepCtx, sprite, strings.NewReader(script), int64(len(script)), bundlePath+".sh"); err != nil {
		return fmt.Errorf("upload preview installer: %w", err)
	}
	out, err := bundleExtractCommand(stepCtx, sprite, script, bundlePath).CombinedOutput()
	if len(out) > 0 {
		fmt.Fprintf(os.Stderr, "%s\n", string(out))
	}
	if err != nil {
		return fmt.Errorf("extract bundle: %w", err)
	}
	return nil
}

func bundleExtractCommand(ctx context.Context, sprite *sprites.Sprite, script, bundlePath string) *sprites.Cmd {
	// Sprite exec encodes argv in the URL. Verify the staged bytes and run
	// that same copy, preserving trailing newlines with a sentinel.
	const run = `set -eo pipefail
script=$(cat -- "$2" && printf .)
script=${script%.}
actual=$(printf '%s' "$script" | sha256sum)
if [ "${actual%% *}" != "$3" ]; then
  echo "preview installer checksum mismatch" >&2
  exit 1
fi
exec bash -c "$script" extract "$1"`
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte(script)))
	return sprite.CommandContext(ctx, "bash", "-c", run, "extract", bundlePath, bundlePath+".sh", digest)
}

//nolint:dupword // shell branches contain repeated fi tokens.
const spriteBundleExtractScript = `set -eu
app_dir=/app
data_dir=/data
bundle=${1:?preview bundle path required}
live_bundle=/tmp/kandev-preview.tar.gz
system_bin_dir=/usr/local/bin
log_dir=/var/log
log_file=$log_dir/kandev.log
uid=$(id -u)
gid=$(id -g)
stage_dir=$app_dir/.kandev-preview-stage.$$
archive_stage=$live_bundle.stage.$$
backup_apps=$app_dir/.kandev-preview-backup.$$.apps
backup_start=$app_dir/.kandev-preview-backup.$$.start
backup_bundle=$live_bundle.backup.$$
apps_backed_up=0
apps_installed=0
start_backed_up=0
start_installed=0
bundle_backed_up=0
bundle_installed=0

fail() {
  printf '%s: %s\n' "$1" "$2" >&2
  exit 1
}

check_directory() {
  path=$1
  stage=$2
  if [ -L "$path" ] || { [ -e "$path" ] && [ ! -d "$path" ]; }; then
    fail "$stage" "refusing unexpected path type"
  fi
}

ensure_directory() {
  path=$1
  stage=$2
  check_directory "$path" "$stage"
  if [ -d "$path" ]; then
    return
  fi
  parent=$(dirname "$path")
  if [ -w "$parent" ] && [ -x "$parent" ]; then
    mkdir -- "$path" || fail "$stage" "could not create directory"
  else
    sudo -n mkdir -- "$path" || fail "$stage" "could not create directory with available permissions"
  fi
}

ensure_directory "$app_dir" "prepare application directory"
if { [ ! -w "$app_dir" ] || [ ! -x "$app_dir" ]; } && [ ! -O "$app_dir" ]; then
  sudo -n chown --no-dereference "$uid:$gid" -- "$app_dir" || fail "prepare application directory" "could not assign command user"
fi
if [ ! -w "$app_dir" ] || [ ! -x "$app_dir" ]; then
  chmod u+rwx -- "$app_dir" || fail "prepare application directory" "could not make directory writable"
fi
check_directory "$app_dir/apps" "prepare application directory"
if [ -L "$bundle" ] || [ ! -f "$bundle" ] || [ "$bundle" = "$live_bundle" ]; then
  fail "read preview bundle" "refusing unexpected bundle path"
fi
if [ -L "$live_bundle" ] || { [ -e "$live_bundle" ] && [ ! -f "$live_bundle" ]; }; then
  fail "publish preview bundle" "refusing unexpected archive path type"
fi
if [ -e "$stage_dir" ] || [ -L "$stage_dir" ] || [ -e "$archive_stage" ] || [ -L "$archive_stage" ]; then
  fail "stage application" "staging path already exists"
fi
mkdir -m 0700 -- "$stage_dir" || fail "stage application" "could not create private staging directory"
cleanup_staging() {
  rm -rf -- "$stage_dir" 2>/dev/null || true
  rm -f -- "$archive_stage" 2>/dev/null || true
}
trap cleanup_staging EXIT

if ! tar -xzf "$bundle" --no-same-owner --no-same-permissions --strip-components=1 -C "$stage_dir" app/; then
  fail "extract application" "archive extraction failed"
fi
check_directory "$stage_dir/apps" "extract application"
binary_dir=$stage_dir/apps/backend/bin
live_binary_dir=$app_dir/apps/backend/bin
for binary in "$binary_dir/kandev" "$binary_dir/agentctl" "$binary_dir/mock-agent"; do
  if [ -L "$binary" ] || [ ! -f "$binary" ]; then
    fail "extract application" "expected a regular application binary"
  fi
  chmod +x -- "$binary" || fail "extract application" "could not mark application binary executable"
done

if [ -e "$backup_apps" ] || [ -L "$backup_apps" ] || [ -e "$backup_start" ] || [ -L "$backup_start" ] || [ -e "$backup_bundle" ] || [ -L "$backup_bundle" ]; then
  fail "publish preview revision" "backup path already exists"
fi
cp -- "$bundle" "$archive_stage" || fail "publish preview bundle" "could not stage complete archive"
chmod 644 -- "$archive_stage" || fail "publish preview bundle" "could not prepare staged archive"

for path in /usr /usr/local "$system_bin_dir"; do
  ensure_directory "$path" "prepare executable links"
done
replace_link() {
  target=$1
  link=$2
  if [ -d "$link" ] && [ ! -L "$link" ]; then
    fail "prepare executable links" "refusing directory at fixed link path"
  fi
  if [ -L "$link" ] && [ "$(readlink -- "$link")" = "$target" ]; then
    return 0
  fi
  parent=$(dirname "$link")
  link_tmp=$link.kandev-preview.$$
  if [ -e "$link_tmp" ] || [ -L "$link_tmp" ]; then
    fail "prepare executable links" "temporary link path already exists"
  fi
  if [ -w "$parent" ] && [ -x "$parent" ]; then
    ln -s -- "$target" "$link_tmp" || fail "prepare executable links" "could not create executable link"
    if ! mv -T -- "$link_tmp" "$link"; then
      rm -f -- "$link_tmp" || true
      fail "prepare executable links" "could not replace executable link"
    fi
  else
    sudo -n ln -s -- "$target" "$link_tmp" || fail "prepare executable links" "could not create executable link"
    if ! sudo -n mv -T -- "$link_tmp" "$link"; then
      sudo -n rm -f -- "$link_tmp" || true
      fail "prepare executable links" "could not replace executable link"
    fi
  fi
}
replace_link "$live_binary_dir/agentctl" "$system_bin_dir/agentctl"
replace_link "$live_binary_dir/mock-agent" "$system_bin_dir/mock-agent"
replace_link "$live_binary_dir/kandev" "$system_bin_dir/kandev"

ensure_directory /var "prepare preview log"
ensure_directory "$log_dir" "prepare preview log"
if [ -L "$log_file" ] || { [ -e "$log_file" ] && [ ! -f "$log_file" ]; }; then
  fail "prepare preview log" "refusing unexpected log path type"
fi
if [ ! -e "$log_file" ]; then
  if [ -w "$log_dir" ] && [ -x "$log_dir" ]; then
    : > "$log_file" || fail "prepare preview log" "could not create log file"
  else
    sudo -n touch -- "$log_file" || fail "prepare preview log" "could not create log file"
  fi
fi
if [ ! -w "$log_file" ]; then
  if [ ! -O "$log_file" ]; then
    sudo -n chown --no-dereference "$uid:$gid" -- "$log_file" || fail "prepare preview log" "could not assign command user"
  fi
  chmod u+rw -- "$log_file" || fail "prepare preview log" "could not make log writable"
fi

check_directory "$data_dir" "reset preview data"
if [ -e "$data_dir" ]; then
  parent=$(dirname "$data_dir")
  if [ -w "$parent" ] && [ -x "$parent" ]; then
    rm -rf -- "$data_dir" || fail "reset preview data" "could not remove prior data"
  else
    sudo -n rm -rf -- "$data_dir" || fail "reset preview data" "could not remove prior data"
  fi
fi
ensure_directory "$data_dir" "prepare preview data"
if { [ ! -w "$data_dir" ] || [ ! -x "$data_dir" ]; } && [ ! -O "$data_dir" ]; then
  sudo -n chown --no-dereference "$uid:$gid" -- "$data_dir" || fail "prepare preview data" "could not assign command user"
fi
if [ ! -w "$data_dir" ] || [ ! -x "$data_dir" ]; then
  chmod u+rwx -- "$data_dir" || fail "prepare preview data" "could not make directory writable"
fi

start_script=$stage_dir/start-kandev.sh
if [ -L "$app_dir/start-kandev.sh" ] || [ -d "$app_dir/start-kandev.sh" ]; then
  fail "write startup script" "refusing unexpected startup path type"
fi
if ! cat > "$start_script" << 'STARTSCRIPT'
#!/bin/bash
set -e
# The origin is baked into the startup script on each deploy. Service
# configuration arguments are not reliably updated for a service that already
# exists, so an existing preview would otherwise keep starting without it.
preview_origin=@PREVIEW_ORIGIN@
mkdir -p /data

# Kill any agentctl orphans from previous runs.
pkill -f agentctl || true
sleep 1
cd /app

export KANDEV_HOME_DIR=/data
export KANDEV_DOCKER_ENABLED=false
export KANDEV_LOG_LEVEL=info
export KANDEV_WEB_TITLE_PREFIX=Preview
export KANDEV_WEB_DIST_DIR=/app/apps/web/dist
# Preview mode: keep the mock agent while loading the built-in agent catalogue
# so Settings can show agents that are available to install.
export KANDEV_MOCK_AGENT=true
# The preview service runs from /app, so the backend's relative dist probes do
# not reach the packaged Vite build under /app/apps/web/dist.
export KANDEV_WEB_DIST_DIR=/app/apps/web/dist
# Browser origin checks use the public Sprite origin, not the internal host the
# proxy forwards upstream.
export KANDEV_PREVIEW_PUBLIC_ORIGIN="$preview_origin"

# Launch through the CLI so the backend runs under the restart supervisor.
exec kandev start \
  --backend-port @BACKEND_PORT@ \
  --verbose \
  --headless \
  > /var/log/kandev.log 2>&1
STARTSCRIPT
then
  fail "write startup script" "could not write startup script"
fi
chmod +x -- "$start_script" || fail "write startup script" "could not mark startup script executable"
echo "=== kandev binary info ==="
ldd "$binary_dir/kandev" 2>&1 || true
echo "==========================="

rollback_revision() {
  rollback_failed=0
  if [ "$bundle_installed" -eq 1 ]; then
    rm -f -- "$live_bundle" || rollback_failed=1
  fi
  if [ "$bundle_backed_up" -eq 1 ]; then
    mv -- "$backup_bundle" "$live_bundle" || rollback_failed=1
  fi
  if [ "$start_installed" -eq 1 ]; then
    rm -f -- "$app_dir/start-kandev.sh" || rollback_failed=1
  fi
  if [ "$start_backed_up" -eq 1 ]; then
    mv -- "$backup_start" "$app_dir/start-kandev.sh" || rollback_failed=1
  fi
  if [ "$apps_installed" -eq 1 ]; then
    rm -rf -- "$app_dir/apps" || rollback_failed=1
  fi
  if [ "$apps_backed_up" -eq 1 ]; then
    mv -- "$backup_apps" "$app_dir/apps" || rollback_failed=1
  fi
  return "$rollback_failed"
}
publish_failure() {
  stage=$1
  message=$2
  if rollback_revision; then
    fail "$stage" "$message"
  fi
  fail "$stage" "$message; could not restore the previous revision"
}

if [ -e "$app_dir/start-kandev.sh" ]; then
  if ! mv -- "$app_dir/start-kandev.sh" "$backup_start"; then
    publish_failure "publish startup script" "could not retain previous startup script"
  fi
  start_backed_up=1
fi
if ! mv -- "$start_script" "$app_dir/start-kandev.sh"; then
  publish_failure "publish startup script" "could not promote staged startup script"
fi
start_installed=1
if [ -e "$live_bundle" ]; then
  if ! mv -- "$live_bundle" "$backup_bundle"; then
    publish_failure "publish preview bundle" "could not retain previous archive"
  fi
  bundle_backed_up=1
fi
if ! mv -- "$archive_stage" "$live_bundle"; then
  publish_failure "publish preview bundle" "could not promote staged archive"
fi
bundle_installed=1
if [ -e "$app_dir/apps" ]; then
  if ! mv -- "$app_dir/apps" "$backup_apps"; then
    publish_failure "publish application" "could not retain previous package"
  fi
  apps_backed_up=1
fi
if ! mv -- "$stage_dir/apps" "$app_dir/apps"; then
  publish_failure "publish application" "could not promote staged package"
fi
apps_installed=1

if [ "$apps_backed_up" -eq 1 ] && ! rm -rf -- "$backup_apps"; then
  sudo -n rm -rf -- "$backup_apps" || printf 'could not remove previous application backup %s\n' "$backup_apps" >&2
fi
if [ "$start_backed_up" -eq 1 ]; then
  rm -f -- "$backup_start" || printf 'could not remove previous startup backup %s\n' "$backup_start" >&2
fi
if [ "$bundle_backed_up" -eq 1 ]; then
  rm -f -- "$backup_bundle" || printf 'could not remove previous archive backup %s\n' "$backup_bundle" >&2
fi`

func buildExtractScript(backendPort int, previewOrigin string) string {
	return strings.NewReplacer(
		"@BACKEND_PORT@", strconv.Itoa(backendPort),
		"@PREVIEW_ORIGIN@", strconv.Quote(previewOrigin),
	).Replace(spriteBundleExtractScript)
}

// deployService stops any running kandev service, registers (or updates) its
// config, then explicitly starts it. Three-step stop → create → start ensures
// the process is restarted on re-deploy and started on first deploy:
//   - StopService terminates any running instance (no-op if none exists).
//   - CreateService is idempotent: creates or updates the service config.
//   - StartService explicitly starts the process regardless of prior state.
func deployService(ctx context.Context, sprite *sprites.Sprite, port int) error {
	// Stop any running instance so StartService always spawns a fresh process.
	// Errors here are best-effort — the service may not exist yet on first deploy.
	stopCtx, stopCancel := context.WithTimeout(ctx, spriteStepTimeout)
	defer stopCancel()
	if stream, err := sprite.StopService(stopCtx, "kandev"); err == nil {
		drainStream(stream)
	}

	createCtx, createCancel := context.WithTimeout(ctx, spriteStepTimeout)
	defer createCancel()

	createStream, err := sprite.CreateService(createCtx, "kandev", &sprites.ServiceRequest{
		Cmd:      "/app/start-kandev.sh",
		HTTPPort: &port,
	})
	if err != nil {
		return fmt.Errorf("create service: %w", err)
	}
	// Drain create stream (informational only).
	for {
		ev, err := createStream.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			_ = createStream.Close()
			return fmt.Errorf("create service stream: %w", err)
		}
		if ev.Type == "error" {
			_ = createStream.Close()
			return fmt.Errorf("create service error: %s", ev.Data)
		}
	}
	_ = createStream.Close()

	// Explicitly start the fresh service.
	startCtx, startCancel := context.WithTimeout(ctx, spriteStepTimeout)
	defer startCancel()

	startStream, err := sprite.StartService(startCtx, "kandev")
	if err != nil {
		return fmt.Errorf("start service: %w", err)
	}
	defer func() { _ = startStream.Close() }()

	return waitForServiceStarted(startStream)
}

// drainStream reads all events from a ServiceStream and closes it.
// Used for informational streams where we don't need to act on the content.
func drainStream(stream *sprites.ServiceStream) {
	defer func() { _ = stream.Close() }()
	for {
		_, err := stream.Next()
		if err != nil {
			return
		}
	}
}

func waitForServiceStarted(stream *sprites.ServiceStream) error {
	// CreateService returns HTTP 200 when the service is registered; the stream
	// carries optional progress events. EOF means the server finished streaming —
	// treat it as success unless we saw an explicit failure event first.
	// On existing sprites the service can start fast enough that no events arrive.
	for {
		event, err := stream.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("service stream: %w", err)
		}
		fmt.Fprintf(os.Stderr, "  [service] type=%s data=%q\n", event.Type, event.Data)
		switch event.Type {
		case "started", "complete":
			return nil
		case "error":
			return fmt.Errorf("service error: %s", event.Data)
		case "exit":
			code := -1
			if event.ExitCode != nil {
				code = *event.ExitCode
			}
			return fmt.Errorf("service exited (code %d) before 'started'", code)
		}
	}
}

// kandevReadyURL returns the readiness endpoint waitForKandev polls, broken
// out so tests can pin the endpoint without going through the sprite exec/
// websocket machinery. /health only proves the bootstrap listener has bound
// the socket (it returns 200 immediately, before the real router is wired
// in); /ready is what flips once the real router is swapped in and requests
// stop getting the bootstrap handler's 503 "starting" response.
func kandevReadyURL(port int) string {
	return fmt.Sprintf("http://localhost:%d/ready", port)
}

// waitForKandev polls the kandev /ready endpoint inside the sprite via
// CommandContext until kandev is ready to serve real traffic or the deadline
// is exceeded. Using the internal address (localhost) avoids Sprites routing
// state that may lag during a service restart triggered by enablePublicURL.
func waitForKandev(ctx context.Context, sprite *sprites.Sprite, port int) error {
	const (
		timeout   = 90 * time.Second
		retryWait = 3 * time.Second
	)
	readyURL := kandevReadyURL(port)
	deadline := time.Now().Add(timeout)

	for time.Now().Before(deadline) {
		checkCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		out, err := sprite.CommandContext(checkCtx, "curl", "-sf", readyURL).Output()
		cancel()

		if err == nil && len(out) > 0 {
			fmt.Fprintf(os.Stderr, "  kandev is ready\n")
			return nil
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(retryWait):
		}
	}

	// Readiness check timed out — fetch logs to help diagnose.
	diag := fetchSpriteLogs(ctx, sprite)
	return fmt.Errorf("kandev did not become ready within %v\n%s", timeout, diag)
}

// fetchSpriteLogs reads log files from the sprite for failure diagnostics.
func fetchSpriteLogs(ctx context.Context, sprite *sprites.Sprite) string {
	logCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	script := `echo "=== /var/log/kandev.log ==="; tail -50 /var/log/kandev.log 2>/dev/null || echo "(empty)"`
	out, err := sprite.CommandContext(logCtx, "bash", "-c", script).CombinedOutput()
	if err != nil {
		return fmt.Sprintf("[log fetch error: %v]\n%s", err, string(out))
	}
	return string(out)
}

// destroySprite destroys the named sprite and returns its creation time for
// runtime calculation. Returns zero time if the sprite was not found.
func destroySprite(ctx context.Context, client *sprites.Client, name string) (time.Time, error) {
	getCtx, cancel := context.WithTimeout(ctx, spriteStepTimeout)
	defer cancel()

	sprite, err := client.GetSprite(getCtx, name)
	if err != nil {
		// The SDK returns a plain fmt.Errorf("sprite not found: %s") for 404s.
		if strings.Contains(err.Error(), "not found") {
			fmt.Fprintf(os.Stderr, "sprite %s not found, skipping destroy\n", name)
			return time.Time{}, nil
		}
		return time.Time{}, fmt.Errorf("get sprite: %w", err)
	}
	createdAt := sprite.CreatedAt

	destroyCtx, destroyCancel := context.WithTimeout(ctx, spriteStepTimeout)
	defer destroyCancel()

	if err := sprite.Delete(destroyCtx); err != nil {
		return createdAt, fmt.Errorf("delete sprite: %w", err)
	}
	fmt.Fprintf(os.Stderr, "sprite %s destroyed\n", name)
	return createdAt, nil
}
