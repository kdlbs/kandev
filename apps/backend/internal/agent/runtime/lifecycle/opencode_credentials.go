package lifecycle

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/agent/managedruntime"
	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/common/opencode"
	"github.com/kandev/kandev/internal/executors/authmode"
	"github.com/kandev/kandev/internal/task/models"
)

const openCodeCredentialMethodID = "agent:opencode-acp:files:0"
const openCodeCredentialAgentID = "opencode-acp"

type openCodeCredentialSource struct {
	env        []string
	executable string
}

func captureOpenCodeCredentialSource() openCodeCredentialSource {
	path, _ := exec.LookPath("npx")
	return openCodeCredentialSource{env: os.Environ(), executable: path}
}

func (s openCodeCredentialSource) export(parent context.Context, runtime managedruntime.OpenCodeRuntime) ([]byte, error) {
	args, err := runtime.CredentialCommand("export")
	if err != nil {
		return nil, err
	}
	if s.executable == "" {
		return nil, errors.New("OpenCode credential export requires npx on the controller source PATH")
	}
	ctx, cancel := context.WithTimeout(parent, 2*time.Minute)
	defer cancel()
	cmd := exec.Command(s.executable, args[1:]...)
	cmd.Env = openCodeCredentialSourceEnv(s.env)
	return collectOpenCodeCredentialExport(ctx, cancel, cmd)
}

func openCodeCredentialSourceEnv(env []string) []string {
	out := make([]string, 0, len(env)+2)
	for _, entry := range env {
		if strings.HasPrefix(entry, "npm_config_loglevel=") ||
			strings.HasPrefix(entry, "npm_config_update_notifier=") {
			continue
		}
		out = append(out, entry)
	}
	return append(out, "npm_config_loglevel=error", "npm_config_update_notifier=false")
}

func (m *Manager) provisionOpenCodeCredentials(ctx context.Context, execution *AgentExecution, client *agentctl.Client) error {
	if execution.AgentID != openCodeCredentialAgentID || execution.RuntimeName == agentruntime.RuntimeStandalone {
		return nil
	}
	if execution.LLMProxy != nil {
		// A proxy launch owns the provider layer. Bootstrap credentials would
		// be a second, conflicting source and must not be copied.
		return nil
	}
	mode := execution.AgentAuthMode
	if mode == "" {
		if raw, _ := execution.MetadataSnapshot()[MetadataKeyAgentAuthMode].(string); raw != "" {
			mode, _ = authmode.Parse(raw)
		}
	}
	if mode == authmode.Executor {
		return nil
	}
	if execution.OpenCodeRuntime.Family != managedruntime.OpenCodeFamilyV2 {
		return nil
	}
	selected := execution.RuntimeName == agentruntime.RuntimeDocker
	var ids []string
	if raw := getMetadataString(execution.MetadataSnapshot(), "remote_credentials"); raw != "" {
		if err := json.Unmarshal([]byte(raw), &ids); err != nil {
			return errors.New("invalid remote credential selection")
		}
		selected = slices.Contains(ids, openCodeCredentialMethodID)
	}
	if !selected {
		return nil
	}
	if _, err := execution.OpenCodeRuntime.CredentialCommand("import"); err != nil {
		return openCodeCredentialBootstrapFailure(execution, "runtime", err)
	}
	if err := client.CheckOpenCodeCredentialCapability(ctx); err != nil {
		return openCodeCredentialBootstrapFailure(execution, "capability", err)
	}
	state, err := client.OpenCodeCredentialStatus(ctx)
	if err != nil {
		return openCodeCredentialBootstrapFailure(execution, "inspection", err)
	}
	if state == opencode.CredentialStorePresent {
		return nil
	}
	data, err := m.openCodeCredentialSource.export(ctx, execution.OpenCodeRuntime)
	if err != nil {
		return openCodeCredentialBootstrapFailure(execution, "export", err)
	}
	if err := client.ImportOpenCodeCredentials(ctx, data); err != nil {
		return openCodeCredentialBootstrapFailure(execution, "import", err)
	}
	return nil
}

func openCodeCredentialBootstrapFailure(execution *AgentExecution, stage string, err error) *BootstrapFailure {
	class := BootstrapClassOpenCodeCredentialInspectionFailed
	detail := "OpenCode credentials could not be inspected on the remote sandbox. Verify the destination OpenCode installation, then retry setup."
	code, _ := opencode.CredentialErrorCodeOf(err)
	switch {
	case errors.Is(err, opencode.ErrCredentialRuntime) || code == opencode.CredentialErrorCodeUnsupportedRuntime:
		detail = opencode.ErrCredentialRuntime.Error()
	case code == opencode.CredentialErrorCodeStorePathUnresolved || stage == "store_path":
		class = BootstrapClassOpenCodeCredentialStoreUnresolved
		detail = "The OpenCode credential store path could not be resolved on the remote sandbox. Check the destination HOME and XDG environment, then retry setup."
	case code == opencode.CredentialErrorCodeStoreLocked:
		detail = "The OpenCode credential store is busy. Retry setup after the current OpenCode operation finishes."
	case code == opencode.CredentialErrorCodeAgentNotIdle:
		detail = "OpenCode credential provisioning requires an idle agent. Wait for the current OpenCode process to finish, then retry setup."
	case stage == "capability":
		if errors.Is(err, agentctl.ErrOpenCodeCredentialCapabilityMissing) {
			detail = "The remote agent controller does not support OpenCode credential provisioning. Update agentctl, then retry setup."
		} else {
			detail = "The remote agent controller capability check could not be completed. Check connectivity to the sandbox, then retry setup."
		}
	case stage == "export":
		detail = "OpenCode credentials could not be exported from the Kandev host. Sign in on the host with a supported V2 CLI, then retry setup."
	case stage == "import" || code == opencode.CredentialErrorCodeImportFailed:
		detail = "OpenCode credentials could not be imported on the remote sandbox. Verify the destination OpenCode installation, then retry setup."
	}
	return &BootstrapFailure{
		Operation: bootstrapOperation(execution),
		Code:      models.AgentErrorCauseCodeUnknown,
		Class:     class,
		Detail:    detail,
		Cause:     err,
	}
}

func collectOpenCodeCredentialExport(ctx context.Context, cancel context.CancelFunc, cmd *exec.Cmd) ([]byte, error) {
	if err := managedruntime.PrepareNPMProjectPrefix(cmd.Args); err != nil {
		return nil, errors.New("could not prepare OpenCode credential export")
	}
	cmd.WaitDelay = 5 * time.Second
	output := credentialExportBuffer{cancel: cancel}
	cmd.Stdout = &output
	err := runOpenCodeExport(ctx, cmd)
	if err != nil {
		return nil, errors.New("OpenCode credential export failed; sign in on the Kandev host with a supported V2 CLI")
	}
	data := output.buffer.Bytes()
	payload, ok := opencode.StripBenignNPMPreamble(data)
	if !ok || len(payload) > 1<<20 {
		return nil, errors.New("OpenCode credential export did not contain accounts")
	}
	var entries []json.RawMessage
	if json.Unmarshal(payload, &entries) != nil || len(entries) == 0 {
		return nil, errors.New("OpenCode credential export did not contain accounts")
	}
	return payload, nil
}

type credentialExportBuffer struct {
	buffer bytes.Buffer
	cancel context.CancelFunc
}

func (b *credentialExportBuffer) Write(data []byte) (int, error) {
	if len(data) > (1<<20)-b.buffer.Len() {
		b.cancel()
		return 0, errors.New("OpenCode credential export exceeded its limit")
	}
	return b.buffer.Write(data)
}

func runOpenCodeExport(ctx context.Context, cmd *exec.Cmd) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	configureCredentialExportProcess(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	stop, err := captureCredentialExportProcess(cmd)
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return err
	}
	defer stop()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		stop()
		<-done //nolint:errcheck // Cancellation is authoritative after the child has been reaped.
		return ctx.Err()
	}
}
