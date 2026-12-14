package lifecycle

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"path"
	"strings"

	"golang.org/x/crypto/ssh"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

// prepareSSHStateLayout provisions the managed private state root on a POSIX
// SSH host and points the selected agent process at it. Windows hosts keep the
// existing remote-home contract and therefore never receive a durable pin.
func (r *SSHExecutor) prepareSSHStateLayout(
	ctx context.Context,
	client *ssh.Client,
	req *ExecutorCreateRequest,
	platform SSHRemotePlatform,
	reconnect bool,
) error {
	if req == nil {
		return nil
	}
	if strings.TrimSpace(req.TaskID) == "" {
		return errors.New("ssh durable state requires a task identity")
	}
	if err := resolveSSHStateLayout(ctx, req, platform); err != nil {
		return err
	}
	if req.StateLayout != string(models.TaskSessionStateLayoutDurableStateV1) {
		return nil
	}
	spec, err := sshDurableAgentSpec(req, platform)
	if err != nil {
		return err
	}
	home, err := r.resolveRemoteAuthHomeDir(ctx, client, req, platform)
	if err != nil {
		return fmt.Errorf("ssh durable state: %w", err)
	}
	root := path.Join(home, ".kandev", "state", req.TaskID)
	dir := path.Join(root, sessionStateHash(req.SessionID), spec.StateSubdir)
	if err := verifySSHStateDirectory(ctx, client, dir, reconnect); err != nil {
		return err
	}
	if _, _, err := runSSHCommand(ctx, client, fmt.Sprintf(
		"umask 077 && mkdir -p %s && chmod 700 %s %s && test -d %s",
		shellQuote(dir), shellQuote(path.Dir(dir)), shellQuote(dir), shellQuote(dir),
	)); err != nil {
		return fmt.Errorf("ssh durable state: create %s: %w", dir, err)
	}
	if err := materializeSSHStateConfig(ctx, client, req, spec, dir); err != nil {
		return err
	}
	if req.Env == nil {
		req.Env = map[string]string{}
	}
	req.Env[spec.StateEnvVar] = dir
	if req.Metadata == nil {
		req.Metadata = map[string]interface{}{}
	}
	req.Metadata[MetadataKeySSHStateRoot] = root
	req.Metadata[MetadataKeyAgentStateDir] = dir
	return nil
}

// resolveSSHStateLayout gates the pin on the actual host platform and the
// credentials that can be delivered to the remote process. Unsupported hosts
// keep the compatibility remote-home path.
func resolveSSHStateLayout(ctx context.Context, req *ExecutorCreateRequest, platform SSHRemotePlatform) error {
	recorded := models.TaskSessionStateLayout(req.StateLayout)
	if req.StateLayoutKnown && recorded != "" {
		return validateRecordedSSHStateLayout(recorded, req, platform)
	}
	layout := models.TaskSessionStateLayoutEphemeralHomeOnly
	if !req.StateLayoutKnown && historicalLaunch(req) {
		layout = models.TaskSessionStateLayoutLegacyHome
	} else if platform.isKnown() && !isWindowsRemotePlatform(platform) && durableStateEligible(req) {
		layout = models.TaskSessionStateLayoutDurableStateV1
	}
	if req.PersistStateLayout != nil {
		if err := req.PersistStateLayout(ctx, string(layout)); err != nil {
			return err
		}
	}
	req.StateLayout = string(layout)
	req.StateLayoutKnown = true
	return nil
}

func validateRecordedSSHStateLayout(
	recorded models.TaskSessionStateLayout,
	req *ExecutorCreateRequest,
	platform SSHRemotePlatform,
) error {
	if recorded != models.TaskSessionStateLayoutDurableStateV1 {
		return nil
	}
	if !platform.isKnown() || isWindowsRemotePlatform(platform) {
		return errors.New("ssh durable state is unavailable on this host")
	}
	if !durableStateEligible(req) {
		return errors.New("ssh durable state is incompatible with the current credentials or runtime")
	}
	return nil
}

func sshDurableAgentSpec(
	req *ExecutorCreateRequest,
	platform SSHRemotePlatform,
) (*agents.AgentStateSpec, error) {
	if req.AgentConfig == nil {
		return nil, errors.New("ssh durable state requires an agent")
	}
	spec := agents.StateSpecFor(req.AgentConfig)
	if spec == nil || spec.StateSubdir == "" || spec.StateEnvVar == "" {
		return nil, errors.New("ssh durable state requires a qualified agent state spec")
	}
	if isWindowsRemotePlatform(platform) {
		return nil, errors.New("ssh durable state is unavailable on a Windows host")
	}
	return spec, nil
}

func verifySSHStateDirectory(ctx context.Context, client *ssh.Client, dir string, reconnect bool) error {
	if !reconnect {
		return nil
	}
	ok, err := sshDirectoryExists(ctx, client, dir)
	if err != nil {
		return fmt.Errorf("ssh durable state: verify %s: %w", dir, err)
	}
	if !ok {
		return fmt.Errorf("ssh durable state: pinned directory %s is unavailable", dir)
	}
	return nil
}

func sshDirectoryExists(ctx context.Context, client *ssh.Client, dir string) (bool, error) {
	out, _, err := runSSHCommand(ctx, client,
		"if [ -d "+shellQuote(dir)+" ]; then printf "+durableStateProbeYes+"; else printf no; fi")
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(out) == durableStateProbeYes, nil
}

func materializeSSHStateConfig(
	ctx context.Context,
	client *ssh.Client,
	req *ExecutorCreateRequest,
	spec *agents.AgentStateSpec,
	dir string,
) error {
	if spec.StateConfigRelPath == "" || spec.EphemeralStoreConfig == nil {
		return nil
	}
	target := path.Join(dir, spec.StateConfigRelPath)
	out, _, err := runSSHCommand(ctx, client, "if [ -f "+shellQuote(target)+" ]; then cat "+shellQuote(target)+"; else printf "+durableStateMissingMarker+"; fi")
	if err != nil {
		return fmt.Errorf("ssh durable state: read %s: %w", target, err)
	}
	existing := []byte(out)
	if out == durableStateMissingMarker {
		existing = nil
	}
	merged, err := spec.EphemeralStoreConfig(existing)
	if err != nil {
		return fmt.Errorf("ssh durable state: merge %s: %w", target, err)
	}
	encoded := base64.StdEncoding.EncodeToString(merged)
	if _, _, err := runSSHCommand(ctx, client, fmt.Sprintf(
		"umask 077 && printf %%s %s | base64 -d > %s && chmod 600 %s",
		shellQuote(encoded), shellQuote(target), shellQuote(target),
	)); err != nil {
		return fmt.Errorf("ssh durable state: write %s: %w", target, err)
	}
	return nil
}
