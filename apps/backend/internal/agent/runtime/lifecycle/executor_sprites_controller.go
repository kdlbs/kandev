package lifecycle

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"

	sprites "github.com/superfly/sprites-go"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/scriptengine"
)

type spriteControllerProbeResult string

const (
	spriteControllerProbeHealthy          spriteControllerProbeResult = "healthy"
	spriteControllerProbeAbsent           spriteControllerProbeResult = "absent"
	spriteControllerProbeOccupied         spriteControllerProbeResult = "occupied"
	spriteControllerProbeRunning          spriteControllerProbeResult = "running"
	spriteControllerProbeUnmanaged        spriteControllerProbeResult = "unmanaged"
	spriteControllerProbeWorkspaceMissing spriteControllerProbeResult = "workspace-missing"
	spriteControllerProbeUnknown          spriteControllerProbeResult = "unknown"
)

type spriteControllerLockRef struct {
	token chan struct{}
	refs  int
}

// spriteControllerLocks serializes listener recovery for sessions that share
// one retained Sprite.
type spriteControllerLocks struct {
	mu    sync.Mutex
	locks map[string]*spriteControllerLockRef
}

func newSpriteControllerLocks() *spriteControllerLocks {
	return &spriteControllerLocks{locks: make(map[string]*spriteControllerLockRef)}
}

func (l *spriteControllerLocks) lock(ctx context.Context, spriteName string) (func(), error) {
	l.mu.Lock()
	if l.locks == nil {
		l.locks = make(map[string]*spriteControllerLockRef)
	}
	ref := l.locks[spriteName]
	if ref == nil {
		ref = &spriteControllerLockRef{token: make(chan struct{}, 1)}
		l.locks[spriteName] = ref
	}
	ref.refs++
	l.mu.Unlock()

	select {
	case ref.token <- struct{}{}:
		if err := ctx.Err(); err != nil {
			<-ref.token
			l.releaseRef(spriteName, ref)
			return nil, err
		}
	case <-ctx.Done():
		l.releaseRef(spriteName, ref)
		return nil, ctx.Err()
	}

	var released sync.Once
	return func() {
		released.Do(func() {
			<-ref.token
			l.releaseRef(spriteName, ref)
		})
	}, nil
}

func (l *spriteControllerLocks) releaseRef(spriteName string, ref *spriteControllerLockRef) {
	l.mu.Lock()
	ref.refs--
	if ref.refs == 0 && l.locks[spriteName] == ref {
		delete(l.locks, spriteName)
	}
	l.mu.Unlock()
}

func managedSpritesControllerStart(req *ExecutorCreateRequest, port int) (string, bool) {
	if req == nil || port <= 0 {
		return "", false
	}
	setup := strings.TrimSpace(getMetadataString(req.Metadata, MetadataKeySetupScript))
	if setup == "" || isLegacySpritesPrepareScript(setup) {
		setup = strings.TrimSpace(DefaultPrepareScript("sprites"))
	}
	if setup == "" || setup != strings.TrimSpace(DefaultPrepareScript("sprites")) {
		return "", false
	}
	start := strings.TrimSpace(scriptengine.AgentctlProvider(port, spritesWorkspacePath)()["kandev.agentctl.start"])
	if start == "" {
		return "", false
	}
	if strings.Count(start, " > /tmp/agentctl.log 2>&1 &") != 1 {
		return "", false
	}
	start = strings.Replace(start, " > /tmp/agentctl.log 2>&1 &", " >> /tmp/agentctl.log 2>&1 &", 1)
	return start, true
}

func spritesShouldRecoverController(req *ExecutorCreateRequest, reconnect bool) bool {
	return reconnect && req != nil && req.PreviousExecutionID != ""
}

func recoverSpriteControllerForResume(
	ctx context.Context,
	locks *spriteControllerLocks,
	spriteName string,
	startCommand string,
	probe func(context.Context) (spriteControllerProbeResult, error),
	start func(context.Context) error,
	waitForHealth func(context.Context) error,
) error {
	if ctx == nil || locks == nil || strings.TrimSpace(spriteName) == "" || probe == nil {
		return fmt.Errorf("retained Sprite controller identity is incomplete")
	}
	unlock, err := locks.lock(ctx, spriteName)
	if err != nil {
		return err
	}
	defer unlock()
	if err := ctx.Err(); err != nil {
		return err
	}

	state, err := probe(ctx)
	if err != nil {
		return fmt.Errorf("inspect retained Sprite controller: %w", err)
	}
	return recoverSpriteControllerState(ctx, state, startCommand, start, waitForHealth)
}

func recoverSpriteControllerState(
	ctx context.Context,
	state spriteControllerProbeResult,
	startCommand string,
	start func(context.Context) error,
	waitForHealth func(context.Context) error,
) error {
	switch state {
	case spriteControllerProbeHealthy:
		if waitForHealth == nil {
			return fmt.Errorf("retained Sprite controller health could not be verified")
		}
		return waitForHealth(ctx)
	case spriteControllerProbeAbsent:
		if strings.TrimSpace(startCommand) == "" || start == nil || waitForHealth == nil {
			return fmt.Errorf("retained Sprite controller is absent and its managed launch cannot be verified")
		}
		if err := start(ctx); err != nil {
			return fmt.Errorf("start managed Sprite controller: %w", err)
		}
		if err := waitForHealth(ctx); err != nil {
			return fmt.Errorf("managed Sprite controller did not become healthy: %w", err)
		}
		return nil
	case spriteControllerProbeOccupied:
		return fmt.Errorf("retained Sprite controller port is occupied by an unverified listener")
	case spriteControllerProbeRunning:
		return fmt.Errorf("retained Sprite controller process is still running without a healthy listener")
	case spriteControllerProbeUnmanaged:
		return fmt.Errorf("retained Sprite controller binary cannot be verified as the managed Kandev controller")
	case spriteControllerProbeWorkspaceMissing:
		return fmt.Errorf("retained Sprite workspace could not be verified")
	default:
		return fmt.Errorf("retained Sprite controller state is unknown")
	}
}

func parseSpriteControllerProbe(output []byte) spriteControllerProbeResult {
	switch strings.TrimSpace(string(output)) {
	case string(spriteControllerProbeHealthy):
		return spriteControllerProbeHealthy
	case string(spriteControllerProbeAbsent):
		return spriteControllerProbeAbsent
	case string(spriteControllerProbeOccupied):
		return spriteControllerProbeOccupied
	case string(spriteControllerProbeRunning):
		return spriteControllerProbeRunning
	case string(spriteControllerProbeUnmanaged):
		return spriteControllerProbeUnmanaged
	case string(spriteControllerProbeWorkspaceMissing):
		return spriteControllerProbeWorkspaceMissing
	default:
		return spriteControllerProbeUnknown
	}
}

func spriteControllerProbeScript(port int) string {
	return fmt.Sprintf(`import errno, http.client, json, os, shutil, sys

def get(path):
    connection = http.client.HTTPConnection("127.0.0.1", %d, timeout=2)
    connection.request("GET", path)
    response = connection.getresponse()
    status = response.status
    body = response.read(65537)
    connection.close()
    return status, body

try:
    health_status, health_body = get("/health")
    if not 200 <= health_status < 300 or not health_body:
        print("occupied")
        sys.exit(0)
    identity_status, identity_body = get("/identity")
    if not 200 <= identity_status < 300 or len(identity_body) > 65536:
        print("unknown")
        sys.exit(0)
    identity = json.loads(identity_body)
    capabilities = identity.get("capabilities", [])
    required = {"agent-survival.v1", "agent-delivery.v1"}
    if isinstance(identity.get("server_identity"), str) and identity["server_identity"] and required.issubset(set(capabilities)):
        print("healthy")
    else:
        print("unknown")
    sys.exit(0)
except OSError as error:
    if error.errno != errno.ECONNREFUSED:
        print("unknown")
        sys.exit(0)
except (http.client.HTTPException, ValueError, TypeError, AttributeError):
    print("unknown")
    sys.exit(0)

try:
    process_ids = os.listdir("/proc")
except OSError:
    print("unknown")
    sys.exit(0)
for process_id in process_ids:
    if not process_id.isdigit():
        continue
    try:
        with open("/proc/" + process_id + "/comm", encoding="utf-8") as process_file:
            process_name = process_file.read().strip()
    except FileNotFoundError:
        continue
    except OSError:
        print("unknown")
        sys.exit(0)
    if process_name == "agentctl":
        print("running")
        sys.exit(0)

if not os.path.isdir("/workspace"):
    print("workspace-missing")
    sys.exit(0)

managed_binary = %q
resolved_binary = shutil.which("agentctl")
if resolved_binary is None or os.path.realpath(resolved_binary) != managed_binary or not os.access(managed_binary, os.X_OK):
    print("unmanaged")
else:
    print("absent")
`, port, remoteAgentctlExecutablePath)
}

func (r *SpritesExecutor) probeSpriteController(
	ctx context.Context,
	token string,
	sprite *sprites.Sprite,
	backend spriteBackend,
) (spriteControllerProbeResult, error) {
	out, err := r.runSpriteCommandOutput(ctx, token, sprite, backend, "python3", "-c", spriteControllerProbeScript(r.agentctlPort))
	if err != nil {
		return spriteControllerProbeUnknown, err
	}
	return parseSpriteControllerProbe(out), nil
}

func (r *SpritesExecutor) recoverSpriteController(
	ctx context.Context,
	token string,
	sprite *sprites.Sprite,
	backend spriteBackend,
	req *ExecutorCreateRequest,
) error {
	savedName := getMetadataString(req.Metadata, MetadataKeySpriteName)
	if savedName == "" || sprite == nil || sprite.Name() != savedName {
		return fmt.Errorf("retained Sprite identity could not be verified")
	}
	startCommand, managed := managedSpritesControllerStart(req, r.agentctlPort)
	if !managed {
		startCommand = ""
	}
	return recoverSpriteControllerForResume(ctx, &r.controllerLocks, savedName, startCommand,
		func(ctx context.Context) (spriteControllerProbeResult, error) {
			state, err := r.probeSpriteController(ctx, token, sprite, backend)
			if r.logger != nil {
				if err != nil {
					r.logger.Warn("retained Sprite controller probe failed",
						zap.String("sprite_name", savedName), zap.Error(safeSpriteCommandError(err)))
				} else {
					r.logger.Info("retained Sprite controller probe completed",
						zap.String("sprite_name", savedName), zap.String("result", string(state)))
				}
			}
			if err != nil {
				err = safeSpriteCommandError(err)
			}
			return state, err
		},
		func(ctx context.Context) error {
			env, err := r.spriteControllerLaunchEnv(req)
			if err != nil {
				return err
			}
			_, err = r.runSpriteLauncher(ctx, token, sprite, backend, req, env, []string{"sh", "-c", startCommand}, nil)
			if r.logger != nil {
				if err != nil {
					r.logger.Warn("managed Sprite controller start failed",
						zap.String("sprite_name", savedName), zap.Error(safeSpriteCommandError(err)))
				} else {
					r.logger.Info("managed Sprite controller start completed", zap.String("sprite_name", savedName))
				}
			}
			if err != nil {
				return safeSpriteCommandError(err)
			}
			return nil
		},
		func(ctx context.Context) error {
			err := r.waitForHealth(ctx, sprite, backend, token)
			if r.logger != nil {
				if err != nil {
					r.logger.Warn("managed Sprite controller health check failed",
						zap.String("sprite_name", savedName), zap.Error(safeSpriteCommandError(err)))
				} else {
					r.logger.Info("managed Sprite controller became healthy", zap.String("sprite_name", savedName))
				}
			}
			return err
		})
}

func (r *SpritesExecutor) spriteControllerLaunchEnv(req *ExecutorCreateRequest) ([]string, error) {
	values := make(map[string]string)
	for _, entry := range r.buildSpriteEnv(req.Env, req.AgentctlStartupConfig) {
		key, value, ok := strings.Cut(entry, "=")
		if ok {
			values[key] = value
		}
	}
	if spriteHostLogin(req) {
		delete(values, "GH_TOKEN")
		delete(values, "GITHUB_TOKEN")
	}
	if durableStateLayoutActive(req) {
		controlToken := getMetadataString(req.Metadata, MetadataKeySpritesControlToken)
		if strings.TrimSpace(controlToken) == "" {
			return nil, fmt.Errorf("durable Sprite controller credential is unavailable")
		}
		values["AGENTCTL_AUTH_TOKEN"] = controlToken
		owner := req.TaskEnvironmentID
		if owner == "" {
			owner = req.TaskID
		}
		values["AGENTCTL_DURABLE_STATE_ROOT"] = agentStateSessionsRoot
		values["AGENTCTL_DURABLE_STATE_OWNER"] = owner
	}
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	env := make([]string, 0, len(keys))
	for _, key := range keys {
		env = append(env, key+"="+values[key])
	}
	return env, nil
}
