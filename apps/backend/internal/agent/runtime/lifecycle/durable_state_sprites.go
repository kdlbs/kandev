package lifecycle

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"

	sprites "github.com/superfly/sprites-go"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/task/models"
)

// prepareSpritesStateLayout creates the private per-session state root inside
// the verified Sprite and applies the agent's credential-store overlay.
func (r *SpritesExecutor) prepareSpritesStateLayout(
	ctx context.Context,
	sprite *sprites.Sprite,
	req *ExecutorCreateRequest,
	reconnect bool,
) error {
	if req == nil || sprite == nil ||
		req.StateLayout != string(models.TaskSessionStateLayoutDurableStateV1) {
		return nil
	}
	if req.AgentConfig == nil {
		return fmt.Errorf("sprites durable state requires an agent")
	}
	spec := agents.StateSpecFor(req.AgentConfig)
	if spec == nil || spec.StateSubdir == "" || spec.StateEnvVar == "" {
		return fmt.Errorf("sprites durable state requires a qualified agent state spec")
	}
	dir := getMetadataString(req.Metadata, MetadataKeyAgentStateDir)
	if dir == "" {
		dir = containerAgentStateDir(req.SessionID, spec)
	}
	if reconnect {
		if err := requireSpriteStateDirectory(ctx, sprite, dir); err != nil {
			return err
		}
	}
	command := fmt.Sprintf(
		"umask 077 && mkdir -p %s && chmod 700 %s %s && test -d %s",
		shellQuote(dir), shellQuote(dir), shellQuote(dir), shellQuote(dir),
	)
	if out, err := sprite.CommandContext(ctx, "sh", "-c", command).CombinedOutput(); err != nil {
		return fmt.Errorf("sprites durable state: create %s: %w (%s)", dir, err, out)
	}
	if err := materializeSpriteStateConfig(ctx, sprite, spec, dir); err != nil {
		return err
	}
	if req.Env == nil {
		req.Env = map[string]string{}
	}
	req.Env[spec.StateEnvVar] = dir
	if req.Metadata == nil {
		req.Metadata = map[string]interface{}{}
	}
	req.Metadata[MetadataKeyAgentStateDir] = dir
	return nil
}

// spritesDurableStateEnv exports the controller root before the prepare
// script starts agentctl, because the long-lived process reads its
// environment at startup.
func spritesDurableStateEnv(req *ExecutorCreateRequest) string {
	if req == nil || req.StateLayout != string(models.TaskSessionStateLayoutDurableStateV1) {
		return ""
	}
	owner := req.TaskEnvironmentID
	if owner == "" {
		owner = req.TaskID
	}
	return "umask 077\nexport AGENTCTL_DURABLE_STATE_ROOT=" + shellQuote(agentStateSessionsRoot) + "\n" +
		"export AGENTCTL_DURABLE_STATE_OWNER=" + shellQuote(owner)
}

// reconcileSpritesDurableState uses the same inventory-first ordering as the
// other executors so a delayed sweep cannot remove a new sibling.
func (r *SpritesExecutor) reconcileSpritesDurableState(
	ctx context.Context,
	sprite *sprites.Sprite,
	req *ExecutorCreateRequest,
) {
	if req == nil || sprite == nil || req.StateLayout != string(models.TaskSessionStateLayoutDurableStateV1) {
		return
	}
	token := getMetadataString(req.Metadata, MetadataKeySpritesControlToken)
	getCmd := sprite.CommandContext(ctx, "sh", "-c", "curl -sf --config -")
	getCmd.Stdin = strings.NewReader(spriteCurlConfig(token, "GET",
		fmt.Sprintf("http://localhost:%d/api/v1/durable-state/candidates", r.agentctlPort), nil))
	out, err := getCmd.Output()
	if err != nil {
		r.logger.Debug("sprites durable state candidates unavailable", zap.Error(err))
		return
	}
	var inventory struct {
		Owner      string   `json:"owner"`
		Generation string   `json:"generation"`
		Candidates []string `json:"candidates"`
	}
	if err := json.Unmarshal(out, &inventory); err != nil {
		r.logger.Warn("sprites durable state candidates were malformed", zap.Error(err))
		return
	}
	keep, complete := durableStateKeepSet(ctx, req.DurableStateKeepHashesFn, req.DurableStateKeepHashes)
	if !complete {
		return
	}
	body, err := json.Marshal(map[string]any{
		"owner": inventory.Owner, "generation": inventory.Generation,
		"candidates": inventory.Candidates, "keep_hashes": keep,
	})
	if err != nil {
		return
	}
	cmd := sprite.CommandContext(ctx, "sh", "-c", "curl -sf -X POST --config -")
	cmd.Stdin = strings.NewReader(spriteCurlConfig(token, "POST",
		fmt.Sprintf("http://localhost:%d/api/v1/durable-state/reconcile", r.agentctlPort), body))
	if out, err := cmd.CombinedOutput(); err != nil {
		r.logger.Warn("sprites durable state reconcile failed",
			zap.String("session_id", req.SessionID), zap.String("output", string(out)), zap.Error(err))
	}
}

func spriteCurlConfig(token, method, url string, body []byte) string {
	quote := func(value string) string {
		return "\"" + strings.ReplaceAll(strings.ReplaceAll(value, "\\", "\\\\"), "\"", "\\\"") + "\""
	}
	var builder strings.Builder
	builder.WriteString("header = " + quote("Authorization: Bearer "+token) + "\n")
	builder.WriteString("request = " + quote(method) + "\n")
	builder.WriteString("url = " + quote(url) + "\n")
	if body != nil {
		builder.WriteString("header = " + quote("Content-Type: application/json") + "\n")
		builder.WriteString("data = " + quote(string(body)) + "\n")
	}
	return builder.String()
}

func requireSpriteStateDirectory(ctx context.Context, sprite *sprites.Sprite, dir string) error {
	out, err := sprite.CommandContext(ctx, "sh", "-c",
		"test -d "+shellQuote(dir)+" && printf "+durableStateProbeYes).CombinedOutput()
	if err != nil || string(out) != durableStateProbeYes {
		return fmt.Errorf("sprites durable state: pinned directory %s is unavailable", dir)
	}
	return nil
}

func materializeSpriteStateConfig(
	ctx context.Context,
	sprite *sprites.Sprite,
	spec *agents.AgentStateSpec,
	dir string,
) error {
	if spec.StateConfigRelPath == "" || spec.EphemeralStoreConfig == nil {
		return nil
	}
	target := dir + "/" + spec.StateConfigRelPath
	existing, err := sprite.CommandContext(ctx, "sh", "-c",
		"if [ -f "+shellQuote(target)+" ]; then cat "+shellQuote(target)+"; else printf "+durableStateMissingMarker+"; fi").CombinedOutput()
	if err != nil {
		return fmt.Errorf("sprites durable state: read %s: %w", target, err)
	}
	if string(existing) == durableStateMissingMarker {
		existing = nil
	}
	merged, err := spec.EphemeralStoreConfig(existing)
	if err != nil {
		return fmt.Errorf("sprites durable state: merge %s: %w", target, err)
	}
	encoded := base64.StdEncoding.EncodeToString(merged)
	write := fmt.Sprintf(
		"umask 077 && printf %%s %s | base64 -d > %s && chmod 600 %s",
		shellQuote(encoded), shellQuote(target), shellQuote(target),
	)
	if out, err := sprite.CommandContext(ctx, "sh", "-c", write).CombinedOutput(); err != nil {
		return fmt.Errorf("sprites durable state: write %s: %w (%s)", target, err, out)
	}
	return nil
}
