package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strconv"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/kandev/kandev/internal/agentctl/tracing"
	"github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/agentctl/types/deliverylimits"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/common/startupdiag"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	protocol "github.com/kandev/kandev/pkg/codexappserver"
	ws "github.com/kandev/kandev/pkg/websocket"
	"go.uber.org/zap"
)

// Re-export stream types for convenience.
type (
	AgentEvent                = streams.AgentEvent
	PermissionNotification    = streams.PermissionNotification
	PermissionOption          = streams.PermissionOption
	PermissionRespondRequest  = streams.PermissionRespondRequest
	PermissionRespondResponse = streams.PermissionRespondResponse
	PendingAgentPermission    = streams.PendingAgentPermission
	PermissionResolveResponse = streams.PermissionResolveResponse
	PermissionCancelResponse  = streams.PermissionCancelResponse
)

// PermissionOperationError preserves the stable agentctl permission code for
// authorization-safe translation by higher service layers.
type PermissionOperationError struct {
	Code    string
	Message string
}

// SessionRestoreOperationError preserves the typed restore outcome returned
// by agentctl so lifecycle can distinguish missing native state from a
// transport or provider failure.
type SessionRestoreOperationError struct {
	Code    string
	Message string
	Details map[string]interface{}
}

type SessionLoadResult struct {
	AttachmentAttemptID       string
	WorkflowEndpointConnected bool
}

func (e *SessionRestoreOperationError) Error() string {
	if e == nil || e.Message == "" {
		return "session restore failed"
	}
	return e.Message
}

func (e *PermissionOperationError) Error() string { return e.Message }

func (e *PermissionOperationError) PermissionCode() string { return e.Code }

// AgentInfo contains information about the connected agent.
type AgentInfo struct {
	Name                  string `json:"name"`
	Version               string `json:"version"`
	SupportsSessionResume bool   `json:"supports_session_resume,omitempty"`
	SupportsSessionLoad   bool   `json:"supports_session_load,omitempty"`
}

// InitializeResponse from agentctl
type InitializeResponse struct {
	ACPProtocolVersion uint16               `json:"acp_protocol_version,omitempty"`
	ProcessGeneration  uint64               `json:"process_generation,omitempty"`
	Success            bool                 `json:"success"`
	AgentInfo          *AgentInfo           `json:"agent_info,omitempty"`
	DurableDelivery    *DurableDeliveryInfo `json:"durable_delivery,omitempty"`
	Error              string               `json:"error,omitempty"`
}

// InitializeError preserves bounded process evidence returned by agentctl.
type InitializeError struct {
	Message         string
	StartupEvidence *types.ManagedStartupEvidence
}

func (e *InitializeError) Error() string { return "initialize failed: " + e.Message }

// Initialize sends the ACP initialize request via the agent WebSocket stream.
func (c *Client) Initialize(ctx context.Context, clientName, clientVersion string) (*AgentInfo, error) {
	c.mu.RLock()
	processGeneration := c.processGeneration
	c.mu.RUnlock()
	payload := struct {
		ClientName        string `json:"client_name"`
		ClientVersion     string `json:"client_version"`
		ProcessGeneration uint64 `json:"process_generation,omitempty"`
	}{
		ClientName:        clientName,
		ClientVersion:     clientVersion,
		ProcessGeneration: processGeneration,
	}

	resp, err := c.sendStreamRequest(ctx, "agent.initialize", payload)
	if err != nil {
		return nil, fmt.Errorf("initialize request failed: %w", err)
	}

	if resp.Type == ws.MessageTypeError {
		var errPayload ws.ErrorPayload
		if err := resp.ParsePayload(&errPayload); err != nil {
			return nil, fmt.Errorf("initialize failed: unable to parse error")
		}
		return nil, &InitializeError{
			Message:         errPayload.Message,
			StartupEvidence: managedStartupEvidenceFromDetails(errPayload.Details),
		}
	}

	var result InitializeResponse
	if err := resp.ParsePayload(&result); err != nil {
		return nil, fmt.Errorf("failed to parse initialize response: %w", err)
	}
	c.setDurableDelivery(result.DurableDelivery)
	if !result.Success {
		return nil, fmt.Errorf("initialize failed: %s", result.Error)
	}
	c.setSessionCapabilities(result.AgentInfo)
	c.mu.Lock()
	c.acpProtocolVersion = result.ACPProtocolVersion
	if result.ProcessGeneration != 0 {
		c.processGeneration = result.ProcessGeneration
	}
	c.mu.Unlock()
	return result.AgentInfo, nil
}

func managedStartupEvidenceFromDetails(details map[string]any) *types.ManagedStartupEvidence {
	value, ok := details["startup_evidence"]
	if !ok || value == nil {
		return nil
	}
	data, err := json.Marshal(value)
	if err != nil {
		return nil
	}
	var evidence types.ManagedStartupEvidence
	if err := json.Unmarshal(data, &evidence); err != nil || evidence.ProcessGeneration == 0 {
		return nil
	}
	normalizeManagedStartupEvidence(&evidence)
	return &evidence
}

func normalizeManagedStartupEvidence(evidence *types.ManagedStartupEvidence) {
	if evidence == nil {
		return
	}
	switch evidence.ExitDisposition {
	case types.ManagedStartupExitOrdinary,
		types.ManagedStartupExitIntentional,
		types.ManagedStartupExitSignal,
		types.ManagedStartupExitUnknown:
	default:
		evidence.ExitDisposition = types.ManagedStartupExitUnknown
	}
	if evidence.DiagnosticReason != startupdiag.ReasonMiseConfigUntrusted || !evidence.DiagnosticComplete {
		evidence.DiagnosticReason = ""
	}
}

// NewSessionResponse from agentctl
type NewSessionResponse struct {
	Success             bool                       `json:"success"`
	SessionID           string                     `json:"session_id,omitempty"`
	ModelState          *streams.SessionModelState `json:"model_state,omitempty"`
	AttachmentAttemptID string                     `json:"attachment_attempt_id,omitempty"`
	Error               string                     `json:"error,omitempty"`
	// WorkflowEndpointConnected is set only when the request required proof.
	WorkflowEndpointConnected bool `json:"workflow_endpoint_connected,omitempty"`
}

// createSessionRequest sends a session creation request and parses the response.
// Used by both NewSession and ResetSession which share the same payload/response format.
func (c *Client) createSessionRequest(ctx context.Context, action, cwd string, mcpServers []types.McpServer, additionalDirectories []string) (NewSessionResponse, error) {
	payload := struct {
		Cwd                              string                       `json:"cwd"`
		McpServers                       []types.McpServer            `json:"mcp_servers,omitempty"`
		WorkflowInvocationID             string                       `json:"workflow_invocation_id,omitempty"`
		RequireWorkflowEndpointConnected bool                         `json:"require_workflow_endpoint_connected,omitempty"`
		AdditionalDirectories            []string                     `json:"additional_directories,omitempty"`
		MCPResolution                    []streams.MCPResolutionEntry `json:"mcp_resolution,omitempty"`
	}{Cwd: cwd, McpServers: mcpServers, WorkflowInvocationID: streams.WorkflowInvocationIDFromContext(ctx), RequireWorkflowEndpointConnected: streams.WorkflowEndpointHandshakeRequiredFromContext(ctx), AdditionalDirectories: additionalDirectories, MCPResolution: streams.MCPResolutionFromContext(ctx)}

	c.setLastSessionModelState(nil)
	resp, err := c.sendStreamRequest(ctx, action, payload)
	if err != nil {
		return NewSessionResponse{}, fmt.Errorf("%s request failed: %w", action, err)
	}

	if resp.Type == ws.MessageTypeError {
		var errPayload ws.ErrorPayload
		if err := resp.ParsePayload(&errPayload); err != nil {
			return NewSessionResponse{}, fmt.Errorf("%s failed: unable to parse error", action)
		}
		if authenticationError := sessionOperationAuthenticationError(action, resp, errPayload); authenticationError != nil {
			return NewSessionResponse{}, authenticationError
		}
		return NewSessionResponse{}, fmt.Errorf("%s failed: %s", action, errPayload.Message)
	}

	var result NewSessionResponse
	if err := resp.ParsePayload(&result); err != nil {
		return NewSessionResponse{}, fmt.Errorf("failed to parse %s response: %w", action, err)
	}
	if !result.Success {
		return NewSessionResponse{}, fmt.Errorf("%s failed: %s", action, result.Error)
	}
	c.setSessionSetupModelState(result.SessionID, result.ModelState)
	c.setLastAttachmentAttemptID(result.AttachmentAttemptID)
	return result, nil
}

// NewSession creates a new ACP session via the agent WebSocket stream.
func (c *Client) NewSession(ctx context.Context, cwd string, mcpServers []types.McpServer) (string, error) {
	result, err := c.NewSessionWithResult(ctx, cwd, mcpServers)
	return result.SessionID, err
}

// NewSessionWithAdditionalDirectories creates a new ACP session with
// server-granted writable roots.
func (c *Client) NewSessionWithAdditionalDirectories(ctx context.Context, cwd string, mcpServers []types.McpServer, directories []string) (string, error) {
	result, err := c.NewSessionWithResultAndAdditionalDirectories(ctx, cwd, mcpServers, directories)
	return result.SessionID, err
}

// ResetSession creates a new session on the same connection, resetting context without
// restarting the subprocess. Returns the new session ID or an error if not supported.
func (c *Client) ResetSession(ctx context.Context, cwd string, mcpServers []types.McpServer) (string, error) {
	result, err := c.ResetSessionWithResult(ctx, cwd, mcpServers)
	return result.SessionID, err
}

// NewSessionWithResult returns the identity from this exact request.
func (c *Client) NewSessionWithResult(ctx context.Context, cwd string, servers []types.McpServer) (NewSessionResponse, error) {
	return c.NewSessionWithResultAndAdditionalDirectories(ctx, cwd, servers, nil)
}

// NewSessionWithResultAndAdditionalDirectories returns the identity from this exact request with writable roots.
func (c *Client) NewSessionWithResultAndAdditionalDirectories(ctx context.Context, cwd string, servers []types.McpServer, directories []string) (NewSessionResponse, error) {
	return c.createSessionRequest(ctx, agentSessionNewAction, cwd, servers, directories)
}

// ResetSessionWithResult returns the identity from this exact reset.
func (c *Client) ResetSessionWithResult(ctx context.Context, cwd string, servers []types.McpServer) (NewSessionResponse, error) {
	return c.ResetSessionWithResultAndAdditionalDirectories(ctx, cwd, servers, nil)
}

// ResetSessionWithResultAndAdditionalDirectories returns the identity from this exact reset with writable roots.
func (c *Client) ResetSessionWithResultAndAdditionalDirectories(ctx context.Context, cwd string, servers []types.McpServer, directories []string) (NewSessionResponse, error) {
	return c.createSessionRequest(ctx, agentSessionResetAction, cwd, servers, directories)
}

// ResetSessionWithAdditionalDirectories resets the session with server-granted writable roots.
func (c *Client) ResetSessionWithAdditionalDirectories(ctx context.Context, cwd string, mcpServers []types.McpServer, directories []string) (string, error) {
	result, err := c.ResetSessionWithResultAndAdditionalDirectories(ctx, cwd, mcpServers, directories)
	return result.SessionID, err
}

// LoadSession resumes an existing ACP session via the agent WebSocket stream.
// mcpServers are forwarded to the agentctl handler so agents that receive MCP configs
// via the protocol (e.g. Auggie) can reconnect to MCP servers on the new instance.
func (c *Client) LoadSession(ctx context.Context, sessionID string, mcpServers []types.McpServer) error {
	return c.LoadSessionWithPolicyAndAdditionalDirectories(ctx, sessionID, mcpServers, streams.SessionSettingsPolicyStrict, nil)
}

func (c *Client) LoadSessionWithAdditionalDirectories(ctx context.Context, sessionID string, mcpServers []types.McpServer, directories []string) error {
	return c.LoadSessionWithPolicyAndAdditionalDirectories(ctx, sessionID, mcpServers, streams.SessionSettingsPolicyStrict, directories)
}

// LoadSessionWithPolicy restores an existing ACP session while carrying the
// host-selected policy onto its initial settings reports.
func (c *Client) LoadSessionWithPolicy(
	ctx context.Context,
	sessionID string,
	mcpServers []types.McpServer,
	policy streams.SessionSettingsPolicy,
) error {
	_, err := c.LoadSessionWithResult(ctx, sessionID, mcpServers, policy)
	return err
}

func (c *Client) LoadSessionWithResult(ctx context.Context, sessionID string, mcpServers []types.McpServer, policy streams.SessionSettingsPolicy) (string, error) {
	return c.loadSessionRequest(ctx, sessionID, mcpServers, policy, nil)
}

// LoadSessionWithResultAndAdditionalDirectories restores the session with
// server-granted writable roots and returns the attachment attempt identity.
func (c *Client) LoadSessionWithResultAndAdditionalDirectories(ctx context.Context, sessionID string, mcpServers []types.McpServer, policy streams.SessionSettingsPolicy, directories []string) (string, error) {
	return c.loadSessionRequest(ctx, sessionID, mcpServers, policy, directories)
}

func (c *Client) LoadSessionWithEndpointProofAndAdditionalDirectories(ctx context.Context, sessionID string, mcpServers []types.McpServer, policy streams.SessionSettingsPolicy, directories []string) (SessionLoadResult, error) {
	return c.loadSessionRequestWithEndpointProof(ctx, sessionID, mcpServers, policy, directories)
}

// LoadSessionWithPolicyAndAdditionalDirectories applies the host-selected
// settings policy and writable roots to a restored ACP session.
func (c *Client) LoadSessionWithPolicyAndAdditionalDirectories(
	ctx context.Context,
	sessionID string,
	mcpServers []types.McpServer,
	policy streams.SessionSettingsPolicy,
	directories []string,
) error {
	_, err := c.loadSessionRequest(ctx, sessionID, mcpServers, policy, directories)
	return err
}

func (c *Client) loadSessionRequest(
	ctx context.Context,
	sessionID string,
	mcpServers []types.McpServer,
	policy streams.SessionSettingsPolicy,
	directories []string,
) (string, error) {
	result, err := c.loadSessionRequestWithEndpointProof(ctx, sessionID, mcpServers, policy, directories)
	return result.AttachmentAttemptID, err
}

func (c *Client) loadSessionRequestWithEndpointProof(
	ctx context.Context,
	sessionID string,
	mcpServers []types.McpServer,
	policy streams.SessionSettingsPolicy,
	directories []string,
) (SessionLoadResult, error) {
	if policy != streams.SessionSettingsPolicyStrict && policy != streams.SessionSettingsPolicyProviderRestored {
		return SessionLoadResult{}, fmt.Errorf("unsupported session settings policy %q", policy)
	}
	payload := struct {
		SessionID                        string                        `json:"session_id"`
		McpServers                       []types.McpServer             `json:"mcp_servers,omitempty"`
		WorkflowInvocationID             string                        `json:"workflow_invocation_id,omitempty"`
		RequireWorkflowEndpointConnected bool                          `json:"require_workflow_endpoint_connected,omitempty"`
		MCPResolution                    []streams.MCPResolutionEntry  `json:"mcp_resolution,omitempty"`
		AdditionalDirectories            []string                      `json:"additional_directories,omitempty"`
		SessionSettingsPolicy            streams.SessionSettingsPolicy `json:"session_settings_policy,omitempty"`
	}{SessionID: sessionID, McpServers: mcpServers, WorkflowInvocationID: streams.WorkflowInvocationIDFromContext(ctx), RequireWorkflowEndpointConnected: streams.WorkflowEndpointHandshakeRequiredFromContext(ctx), AdditionalDirectories: directories, MCPResolution: streams.MCPResolutionFromContext(ctx)}
	if policy != streams.SessionSettingsPolicyStrict {
		payload.SessionSettingsPolicy = policy
	}

	c.setLastSessionModelState(nil)
	resp, err := c.sendStreamRequest(ctx, agentSessionLoadAction, payload)
	if err != nil {
		return SessionLoadResult{}, fmt.Errorf("load session request failed: %w", err)
	}

	if resp.Type == ws.MessageTypeError {
		var errPayload ws.ErrorPayload
		if err := resp.ParsePayload(&errPayload); err != nil {
			return SessionLoadResult{}, fmt.Errorf("load session failed: unable to parse error")
		}
		if errPayload.Code == "SESSION_RESTORE_REQUIRED" || errPayload.Code == "SESSION_RESTORE_BLOCKED" {
			return SessionLoadResult{}, &SessionRestoreOperationError{
				Code:    errPayload.Code,
				Message: errPayload.Message,
				Details: errPayload.Details,
			}
		}
		if authenticationError := sessionOperationAuthenticationError(agentSessionLoadAction, resp, errPayload); authenticationError != nil {
			return SessionLoadResult{}, authenticationError
		}
		return SessionLoadResult{}, fmt.Errorf("load session failed: %s", errPayload.Message)
	}

	var result struct {
		Success                   bool                       `json:"success"`
		ModelState                *streams.SessionModelState `json:"model_state,omitempty"`
		AttachmentAttemptID       string                     `json:"attachment_attempt_id,omitempty"`
		WorkflowEndpointConnected bool                       `json:"workflow_endpoint_connected,omitempty"`
		Error                     string                     `json:"error,omitempty"`
	}
	if err := resp.ParsePayload(&result); err != nil {
		return SessionLoadResult{}, fmt.Errorf("failed to parse load session response: %w", err)
	}
	if !result.Success {
		return SessionLoadResult{}, fmt.Errorf("load session failed: %s", result.Error)
	}
	c.setSessionSetupModelState(sessionID, result.ModelState)
	c.setLastAttachmentAttemptID(result.AttachmentAttemptID)
	return SessionLoadResult{AttachmentAttemptID: result.AttachmentAttemptID, WorkflowEndpointConnected: result.WorkflowEndpointConnected}, nil
}

// ResumeSession reconnects an existing ACP session without replaying its
// transcript. The agentctl server only permits this when ACP initialize
// advertised sessionCapabilities.resume.
func (c *Client) ResumeSession(ctx context.Context, sessionID, cwd string, mcpServers []types.McpServer) error {
	_, err := c.ResumeSessionWithResult(ctx, sessionID, cwd, mcpServers)
	return err
}

func (c *Client) ResumeSessionWithResult(ctx context.Context, sessionID, cwd string, mcpServers []types.McpServer) (string, error) {
	payload := struct {
		SessionID            string                       `json:"session_id"`
		Cwd                  string                       `json:"cwd"`
		McpServers           []types.McpServer            `json:"mcp_servers,omitempty"`
		WorkflowInvocationID string                       `json:"workflow_invocation_id,omitempty"`
		MCPResolution        []streams.MCPResolutionEntry `json:"mcp_resolution,omitempty"`
	}{SessionID: sessionID, Cwd: cwd, McpServers: mcpServers, WorkflowInvocationID: streams.WorkflowInvocationIDFromContext(ctx), MCPResolution: streams.MCPResolutionFromContext(ctx)}

	c.setLastSessionModelState(nil)
	resp, err := c.sendStreamRequest(ctx, agentSessionResumeAction, payload)
	if err != nil {
		return "", fmt.Errorf("resume session request failed: %w", err)
	}
	if resp.Type == ws.MessageTypeError {
		var errPayload ws.ErrorPayload
		if err := resp.ParsePayload(&errPayload); err != nil {
			return "", fmt.Errorf("resume session failed: unable to parse error")
		}
		if authenticationError := sessionOperationAuthenticationError(agentSessionResumeAction, resp, errPayload); authenticationError != nil {
			return "", authenticationError
		}
		return "", fmt.Errorf("resume session failed: %s", errPayload.Message)
	}
	var result struct {
		Success             bool                       `json:"success"`
		ModelState          *streams.SessionModelState `json:"model_state,omitempty"`
		AttachmentAttemptID string                     `json:"attachment_attempt_id,omitempty"`
		Error               string                     `json:"error,omitempty"`
	}
	if err := resp.ParsePayload(&result); err != nil {
		return "", fmt.Errorf("failed to parse resume session response: %w", err)
	}
	if !result.Success {
		return "", fmt.Errorf("resume session failed: %s", result.Error)
	}
	c.setSessionSetupModelState(sessionID, result.ModelState)
	c.setLastAttachmentAttemptID(result.AttachmentAttemptID)
	return result.AttachmentAttemptID, nil
}

func (c *Client) setSessionSetupModelState(sessionID string, state *streams.SessionModelState) {
	if state == nil {
		return
	}
	setup := *state
	if setup.SessionID == "" {
		setup.SessionID = sessionID
	}
	c.setLastSessionModelState(&setup)
}

// ForkSession asks the current provider session to fork through a completed
// turn. The operation is not retried because an interrupted response is
// ambiguous at the provider boundary.
func (c *Client) ForkSession(ctx context.Context, sessionID, completedTurnID string) (string, error) {
	if sessionID == "" || completedTurnID == "" {
		return "", errors.New("session ID and completed turn ID are required")
	}
	resp, err := c.sendStreamRequest(ctx, "agent.session.fork", struct {
		SessionID       string `json:"session_id"`
		CompletedTurnID string `json:"completed_turn_id"`
	}{SessionID: sessionID, CompletedTurnID: completedTurnID})
	if err != nil {
		return "", fmt.Errorf("fork session request failed: %w", err)
	}
	if resp.Type == ws.MessageTypeError {
		var payload ws.ErrorPayload
		if err := resp.ParsePayload(&payload); err != nil {
			return "", errors.New("fork session failed: unable to parse error")
		}
		if payload.Code == ws.ErrorCodeConflict {
			return "", fmt.Errorf("%w: %s", protocol.ErrForkPrecondition, payload.Message)
		}
		return "", fmt.Errorf("fork session failed: %s", payload.Message)
	}
	var result struct {
		Success   bool   `json:"success"`
		SessionID string `json:"session_id"`
		Error     string `json:"error"`
	}
	if err := resp.ParsePayload(&result); err != nil {
		return "", fmt.Errorf("failed to parse fork session response: %w", err)
	}
	if !result.Success || result.SessionID == "" {
		if result.Error == "" {
			result.Error = "response omitted forked session ID"
		}
		return "", fmt.Errorf("fork session failed: %s", result.Error)
	}
	return result.SessionID, nil
}

// ModeResult reports which mode the agent ended up in after a mode change.
// A clamped or unobserved mode must not read as a clean apply, so the caller
// receives the agent's own answer rather than an echo of the request.
type ModeResult struct {
	Requested string `json:"requested"`
	Effective string `json:"effective"`
	Confirmed bool   `json:"confirmed"`
}

// ConfigurationResult is an ACP config option result returned by the
// correlated setter response.
type ConfigurationResult = streams.ConfigurationResult

// Applied reports whether the agent confirmed the exact requested mode.
func (r ModeResult) Applied() bool {
	return r.Confirmed && r.Effective == r.Requested
}

// SetMode changes the agent's session mode via the agent WebSocket stream.
func (c *Client) SetMode(ctx context.Context, sessionID, modeID string) (ModeResult, error) {
	payload := struct {
		SessionID string `json:"session_id"`
		ModeID    string `json:"mode_id"`
	}{SessionID: sessionID, ModeID: modeID}

	result := ModeResult{Requested: modeID}

	resp, err := c.sendStreamRequest(ctx, "agent.session.set_mode", payload)
	if err != nil {
		return result, fmt.Errorf("set mode request failed: %w", err)
	}

	if resp.Type == ws.MessageTypeError {
		var errPayload ws.ErrorPayload
		if err := resp.ParsePayload(&errPayload); err != nil {
			return result, fmt.Errorf("set mode failed: unable to parse error")
		}
		return result, fmt.Errorf("set mode failed: %s", errPayload.Message)
	}

	// An older agentctl answers without the result body. Leaving Confirmed
	// false there is correct: nothing observed the applied mode.
	if err := resp.ParsePayload(&result); err != nil {
		return ModeResult{Requested: modeID}, nil
	}
	if result.Requested == "" {
		result.Requested = modeID
	}
	return result, nil
}

// SetSessionTitle forwards a local session label to the running capable agent.
func (c *Client) SetSessionTitle(ctx context.Context, sessionID, title string) (string, error) {
	payload := struct {
		SessionID string `json:"session_id"`
		Title     string `json:"title"`
	}{SessionID: sessionID, Title: title}
	resp, err := c.sendStreamRequest(ctx, "agent.session.set_title", payload)
	if err != nil {
		return "", fmt.Errorf("set session title request failed: %w", err)
	}
	if resp.Type == ws.MessageTypeError {
		var errPayload ws.ErrorPayload
		if err := resp.ParsePayload(&errPayload); err != nil {
			return "", fmt.Errorf("set session title failed: unable to parse error")
		}
		return "", fmt.Errorf("set session title failed: %s", errPayload.Message)
	}
	var result struct {
		Title string `json:"title"`
	}
	if err := resp.ParsePayload(&result); err != nil {
		return "", nil
	}
	return result.Title, nil
}

// SetModel changes the agent's model via the agent WebSocket stream.
func (c *Client) SetModel(ctx context.Context, modelID string) error {
	_, err := c.SetModelWithResult(ctx, modelID)
	return err
}

// SetModelWithResult reads the effective model and any catalog evidence from
// the correlated setter response. Older agentctl peers remain unconfirmed.
func (c *Client) SetModelWithResult(ctx context.Context, modelID string) (streams.ConfigurationResult, error) {
	result := streams.ConfigurationResult{Requested: modelID}
	payload := struct {
		ModelID string `json:"model_id"`
	}{ModelID: modelID}

	resp, err := c.sendStreamRequest(ctx, "agent.session.set_model", payload)
	if err != nil {
		return result, fmt.Errorf("set model request failed: %w", err)
	}

	if resp.Type == ws.MessageTypeError {
		var errPayload ws.ErrorPayload
		if err := resp.ParsePayload(&errPayload); err != nil {
			return result, fmt.Errorf("set model failed: unable to parse error")
		}
		return result, fmt.Errorf("set model failed: %s", errPayload.Message)
	}

	if err := resp.ParsePayload(&result); err != nil {
		return streams.ConfigurationResult{Requested: modelID}, nil
	}
	if result.Requested == "" {
		result.Requested = modelID
	}
	return result, nil
}

// SetConfigOption sets a session config option via the agent WebSocket stream.
func (c *Client) SetConfigOption(ctx context.Context, configID, value string) error {
	return c.SetConfigOptionWithPolicy(ctx, configID, value, streams.SessionSettingsPolicyStrict)
}

// SetConfigOptionWithResult returns only the value present in the correlated
// setter response. A missing value stays unconfirmed.
func (c *Client) SetConfigOptionWithResult(ctx context.Context, configID, value string) (streams.ConfigurationResult, error) {
	return c.SetConfigOptionWithPolicyResult(ctx, configID, value, streams.SessionSettingsPolicyStrict)
}

// SetConfigOptionWithPolicy applies a startup config option and carries its
// host-selected provenance to the adapter's convergence event.
func (c *Client) SetConfigOptionWithPolicy(
	ctx context.Context,
	configID, value string,
	policy streams.SessionSettingsPolicy,
) error {
	_, err := c.setConfigOption(ctx, configID, value, policy, false)
	return err
}

// SetConfigOptionWithPolicyResult applies a config option and returns any
// provider-reported value from that exact response.
func (c *Client) SetConfigOptionWithPolicyResult(
	ctx context.Context,
	configID, value string,
	policy streams.SessionSettingsPolicy,
) (streams.ConfigurationResult, error) {
	return c.setConfigOption(ctx, configID, value, policy, true)
}

func (c *Client) setConfigOption(
	ctx context.Context,
	configID, value string,
	policy streams.SessionSettingsPolicy,
	includeConfigurationResult bool,
) (streams.ConfigurationResult, error) {
	result := streams.ConfigurationResult{ConfigID: configID, Requested: value}
	if policy != streams.SessionSettingsPolicyStrict && policy != streams.SessionSettingsPolicyProviderRestored {
		return result, fmt.Errorf("unsupported session settings policy %q", policy)
	}
	payload := struct {
		ConfigID                   string                        `json:"config_id"`
		Value                      string                        `json:"value"`
		SessionSettingsPolicy      streams.SessionSettingsPolicy `json:"session_settings_policy,omitempty"`
		IncludeConfigurationResult bool                          `json:"include_configuration_result,omitempty"`
	}{ConfigID: configID, Value: value, IncludeConfigurationResult: includeConfigurationResult}
	if policy != streams.SessionSettingsPolicyStrict {
		payload.SessionSettingsPolicy = policy
	}

	resp, err := c.sendStreamRequest(ctx, "agent.session.set_config_option", payload)
	if err != nil {
		return result, fmt.Errorf("set config option request failed: %w", err)
	}

	if resp.Type == ws.MessageTypeError {
		var errPayload ws.ErrorPayload
		if err := resp.ParsePayload(&errPayload); err != nil {
			return result, fmt.Errorf("set config option failed: unable to parse error")
		}
		if errPayload.Code == ws.ErrorCodeValidation {
			return result, fmt.Errorf("set config option failed: %s", errPayload.Message)
		}
		return result, fmt.Errorf("set config option outcome uncertain: %s", errPayload.Message)
	}

	if !includeConfigurationResult {
		return result, nil
	}
	if err := resp.ParsePayload(&result); err != nil {
		return streams.ConfigurationResult{ConfigID: configID, Requested: value}, nil
	}
	if result.ConfigID == "" {
		result.ConfigID = configID
	}
	if result.Requested == "" {
		result.Requested = value
	}
	return result, nil
}

// Authenticate triggers authentication for a given auth method via the agent WebSocket stream.
func (c *Client) Authenticate(ctx context.Context, methodID string) error {
	payload := struct {
		MethodID string `json:"method_id"`
	}{MethodID: methodID}

	resp, err := c.sendStreamRequest(ctx, "agent.session.authenticate", payload)
	if err != nil {
		return fmt.Errorf("authenticate request failed: %w", err)
	}

	if resp.Type == ws.MessageTypeError {
		var errPayload ws.ErrorPayload
		if err := resp.ParsePayload(&errPayload); err != nil {
			return fmt.Errorf("authenticate failed: unable to parse error")
		}
		return fmt.Errorf("authenticate failed: %s", errPayload.Message)
	}

	return nil
}

// Prompt sends a fire-and-forget prompt to the agent via the agent WebSocket stream.
// The server returns an accepted response immediately; completion is signaled via stream events.
// Attachments (images) are passed to the agent if provided.
func (c *Client) Prompt(
	ctx context.Context,
	text string,
	attachments []v1.MessageAttachment,
	promptGeneration uint64,
) error {
	return c.prompt(ctx, text, attachments, promptGeneration, false, "")
}

// PromptWithSubmissionID sends a prompt with a backend-owned durable delivery
// identity. Empty IDs retain the ordinary request-correlation behavior.
func (c *Client) PromptWithSubmissionID(
	ctx context.Context,
	text string,
	attachments []v1.MessageAttachment,
	promptGeneration uint64,
	submissionID string,
) error {
	return c.prompt(ctx, text, attachments, promptGeneration, false, submissionID)
}

// PromptSteer sends a prompt with the steer flag set, asking agentctl to deliver
// it into a turn that is still generating rather than serializing behind it.
// agentctl honors this only when its adapter can steer and the connected agent
// advertised the capability; otherwise it falls back to an ordinary prompt.
func (c *Client) PromptSteer(
	ctx context.Context,
	text string,
	attachments []v1.MessageAttachment,
	promptGeneration uint64,
) error {
	return c.prompt(ctx, text, attachments, promptGeneration, true, "")
}

// PromptSteerWithSubmissionID is the durable-identity variant of PromptSteer.
func (c *Client) PromptSteerWithSubmissionID(
	ctx context.Context,
	text string,
	attachments []v1.MessageAttachment,
	promptGeneration uint64,
	submissionID string,
) error {
	return c.prompt(ctx, text, attachments, promptGeneration, true, submissionID)
}

type workflowPrefixKey struct{}

// WithWorkflowPrefix identifies the backend-generated part of the outbound
// prompt. Older executors still receive the complete text.
func WithWorkflowPrefix(ctx context.Context, prefix string) context.Context {
	return context.WithValue(ctx, workflowPrefixKey{}, prefix)
}

func (c *Client) promptOnce(
	ctx context.Context,
	text string,
	attachments []v1.MessageAttachment,
	promptGeneration uint64,
	steer bool,
	submissionID string,
) error {
	c.setLastDeliverySubmissionID("")
	prefix, _ := ctx.Value(workflowPrefixKey{}).(string)
	payload := struct {
		WorkflowPrefix       string                 `json:"workflow_prefix,omitempty"`
		Text                 string                 `json:"text"`
		Attachments          []v1.MessageAttachment `json:"attachments,omitempty"`
		PromptGeneration     uint64                 `json:"prompt_generation,omitempty"`
		DeliverySubmissionID string                 `json:"delivery_submission_id,omitempty"`
		Steer                bool                   `json:"steer,omitempty"`
	}{
		Text: text, Attachments: attachments, PromptGeneration: promptGeneration,
		DeliverySubmissionID: submissionID, Steer: steer, WorkflowPrefix: prefix,
	}

	resp, err := c.sendStreamRequest(ctx, "agent.prompt", payload)
	if err != nil {
		return fmt.Errorf("prompt request failed: %w", err)
	}

	if resp.Type == ws.MessageTypeError {
		var errPayload ws.ErrorPayload
		if err := resp.ParsePayload(&errPayload); err != nil {
			return fmt.Errorf("prompt failed: unable to parse error")
		}
		if storageErr := promptStorageError(errPayload); storageErr != nil {
			return storageErr
		}
		if isDeliveryRecoveringRefusal(errPayload) {
			return fmt.Errorf("prompt failed: %s: %w", errPayload.Message, ErrDeliveryRecovering)
		}
		if kind, _ := errPayload.Details["kind"].(string); kind == "scheduled_turn_active" {
			return fmt.Errorf("prompt failed: %s: %w", errPayload.Message, ErrScheduledTurnActive)
		}
		if kind, _ := errPayload.Details["kind"].(string); kind == streams.PromptRefusalAdmissionDeferred {
			return fmt.Errorf("prompt failed: %s: %w", errPayload.Message,
				&RequestNotSentError{Err: streams.ErrPromptAdmissionDeferred})
		}
		return fmt.Errorf("prompt failed: %s", errPayload.Message)
	}

	var result struct {
		Success      bool   `json:"success"`
		SubmissionID string `json:"submission_id,omitempty"`
		Error        string `json:"error,omitempty"`
	}
	if err := resp.ParsePayload(&result); err != nil {
		return fmt.Errorf("failed to parse prompt response: %w", err)
	}
	if !result.Success {
		c.logger.Warn("prompt returned failure response", zap.String("error", result.Error))
		return fmt.Errorf("prompt failed: %s", result.Error)
	}
	if result.SubmissionID != "" {
		c.setLastDeliverySubmissionID(result.SubmissionID)
	}
	return nil
}

// Note: AgentEvent, PermissionNotification, PermissionOption, and
// PermissionRespondRequest are re-exported from streams package at the top of this file.

// MCPHandler is the interface for handling MCP requests from agentctl.
type MCPHandler interface {
	// Dispatch handles an MCP request and returns a response.
	Dispatch(ctx context.Context, msg *ws.Message) (*ws.Message, error)
}

// StreamUpdates opens a WebSocket connection for streaming agent events.
// Events include message chunks, reasoning, tool calls, plan updates, and completion/error.
// If mcpHandler is provided, MCP requests from agentctl will be dispatched to it and responses sent back.
// If onDisconnect is provided, it is called when the WebSocket read goroutine exits (e.g., on error or close).
func (c *Client) StreamUpdates(ctx context.Context, handler func(AgentEvent), mcpHandler MCPHandler, onDisconnect func(err error)) error {
	return c.StreamUpdatesFrom(ctx, handler, mcpHandler, onDisconnect, 0)
}

// StreamUpdatesFrom opens the updates stream after a committed delivery
// sequence. A zero cursor preserves the original first-connect behavior.
func (c *Client) StreamUpdatesFrom(ctx context.Context, handler func(AgentEvent), mcpHandler MCPHandler, onDisconnect func(err error), after uint64) error {
	return c.StreamUpdatesFromWithOwner(ctx, handler, mcpHandler, onDisconnect, after, nil)
}

// StreamUpdatesFromWithOwner opens an update stream and reports its accepted
// connection owner before the stream starts dispatching agent events.
func (c *Client) StreamUpdatesFromWithOwner(
	ctx context.Context,
	handler func(AgentEvent),
	mcpHandler MCPHandler,
	onDisconnect func(err error),
	after uint64,
	onConnected func(ownerID uint64),
) error {
	return c.StreamUpdatesFromWithDialContext(ctx, ctx, handler, mcpHandler, onDisconnect, after, onConnected)
}

// StreamUpdatesFromWithDialContext bounds the pending dial independently of the installed reader.
func (c *Client) StreamUpdatesFromWithDialContext(
	ctx, dialParent context.Context,
	handler func(AgentEvent),
	mcpHandler MCPHandler,
	onDisconnect func(err error),
	after uint64,
	onConnected func(ownerID uint64),
) error {
	attempt, streamCtx, err := c.beginUpdatesStreamDialWithParent(ctx, dialParent)
	if err != nil {
		return err
	}
	const wsRoute = "/api/v1/agent/stream"
	// Retained sidecars may predate stage metadata; they ignore this query.
	route := wsRoute + "?stage=1"
	if after > 0 {
		route += "&after=" + strconv.FormatUint(after, 10)
	}

	conn, _, err := c.dialWebSocketWithConn(attempt.ctx, route, c.wsAuthHeaders(), func(conn net.Conn) error {
		return c.registerUpdatesStreamDialConn(attempt, conn)
	})
	if err != nil {
		if ctxErr := updatesStreamDialContextError(attempt); ctxErr != nil {
			err = ctxErr
		}
		c.retireUpdatesStreamDial(attempt)
		return fmt.Errorf("failed to connect to updates stream: %w", err)
	}

	cancel, err := c.completeUpdatesStreamDial(attempt, conn)
	if err != nil {
		return fmt.Errorf("failed to connect to updates stream: %w", err)
	}

	c.logger.Info("connected to updates stream", zap.String("path", wsRoute))
	stage := newUpdateStreamStage(attempt.ownerID)
	stage.connected.Store(true)
	c.mu.Lock()
	if c.agentStreamConn == conn {
		c.updateStage.Store(stage)
	}
	c.mu.Unlock()
	if onConnected != nil {
		onConnected(attempt.ownerID)
	}

	// writeMessage uses the shared stream write mutex for thread-safe writes.
	// A write on a closed connection surfaces a closed-network-connection
	// error: make it obvious which stream went away instead of letting
	// callers misread it as an application error.
	writeMessage := func(data []byte) error {
		c.streamWriteMu.Lock()
		defer c.streamWriteMu.Unlock()
		if err := conn.WriteMessage(websocket.TextMessage, data); err != nil {
			return fmt.Errorf("agent stream connection is closed: %w", err)
		}
		return nil
	}

	go func() {
		defer cancel()
		c.readUpdatesStream(streamCtx, conn, handler, mcpHandler, onDisconnect, writeMessage, stage)
	}()

	return nil
}

// HasAgentStream reports whether the agent updates WebSocket is currently
// connected. Used to avoid opening a second stream on resume/restart.
func (c *Client) HasAgentStream() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.agentStreamConn != nil
}

// HasPendingUpdatesStreamDial reports whether an updates-stream dial is in
// progress, including one waiting for the WebSocket upgrade response.
func (c *Client) HasPendingUpdatesStreamDial() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.updatesDial != nil
}

// readUpdatesStream is the read loop for the agent updates WebSocket stream.
//
// Agent events (message_chunk, tool_call, complete, ...) are NOT run inline on
// this loop. They are handed, in order, to a single dispatchAgentEvents worker
// goroutine through a bounded reader-side queue. This keeps the read loop
// free to deliver request/response frames (e.g. the agent.cancel response) even
// while an event handler is blocked.
//
// Why this matters: handler → orchestrator.handleAgentReady acquires the
// per-session cancelInFlight guard. During a user cancel, Service.CancelAgent
// holds that guard while blocked in agentctl.Client.Cancel → sendStreamRequest,
// waiting for the agent.cancel response frame. If the `complete` event's
// handler ran inline here, this loop would block on the guard and never read
// the response frame the guard holder is waiting for — a cross-goroutine
// deadlock (both sides waited ~forever in production; see the goroutine dump on
// task 544afdae). Offloading handler execution lets the response frame land
// immediately, the cancel returns, the guard releases, and the deferred
// handleAgentReady then safely no-ops.
//
// The queue is bounded so a permanently blocked handler cannot exhaust the
// backend process. A full queue closes the stream; committed events remain
// recoverable through the agentctl journal on the next connection. enqueue
// never blocks the read loop, so a burst cannot starve a cancel response.
func (c *Client) readUpdatesStream(
	ctx context.Context,
	conn *websocket.Conn,
	handler func(AgentEvent),
	mcpHandler MCPHandler,
	onDisconnect func(err error),
	writeMessage func([]byte) error,
	stage *updateStreamStage,
) {
	// Ordered, single-worker dispatch preserves per-stream event ordering while
	// decoupling handler execution from response-frame delivery.
	events := newAgentEventQueue()
	workerDone := make(chan struct{})
	go c.dispatchAgentEvents(handler, events, workerDone, stage)

	var lastErr error
	var nativeQuestions nativeQuestionDispatch
	defer func() {
		stage.connected.Store(false)
		// Clean up this connection's pending requests BEFORE draining the worker. On a
		// connection drop mid-cancel, a worker handler
		// (orchestrator.handleAgentReady) can block acquiring the per-session
		// cancelInFlight guard that an in-flight Service.CancelAgent holds
		// while it waits inside sendStreamRequest for the agent.cancel
		// response frame. cleanupPendingRequests closes that pending response
		// channel, unblocking CancelAgent so it releases the guard, which lets
		// the blocked handler finish and the worker exit. Draining first
		// (<-workerDone) would wait on that handler forever, so cleanup could
		// never run — the exact deadlock class this stream rework fixes, but on
		// the disconnect path. A replacement stream's requests remain pending.
		c.cleanupPendingRequests(conn)

		// Stop the worker and wait for the in-flight handler to unwind before
		// signaling disconnect, so the drain barrier semantics callers rely on
		// (promptDoneCh signaling, status updates) still hold.
		events.close()
		<-workerDone

		c.mu.Lock()
		// A startup retry can install a replacement connection before the
		// first reader's deferred cleanup runs. Only the reader that owns the
		// current connection may clear the shared handle.
		if c.agentStreamConn == conn {
			c.agentStreamConn = nil
		}
		c.mu.Unlock()
		if err := conn.Close(); err != nil {
			c.logger.Debug("failed to close updates websocket", zap.Error(err))
		}
		// Signal disconnect to caller
		if onDisconnect != nil {
			onDisconnect(lastErr)
		}
	}()

	for {
		_, message, err := conn.ReadMessage()
		if err != nil {
			// Retention/admission checks must observe transport loss before the
			// ordered event worker drains. Keep the disconnect callback delayed
			// until after that drain, but retire this connection's live handle now.
			c.mu.Lock()
			if c.agentStreamConn == conn {
				c.agentStreamConn = nil
			}
			c.mu.Unlock()
			if websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway) {
				c.logger.Info("updates stream closed normally")
				// Normal close — don't report as disconnect error
			} else {
				c.logger.Debug("updates stream error", zap.Error(err))
				lastErr = err
			}
			return
		}

		// Try to parse as ws.Message to check message type
		var wsMsg ws.Message
		if err := json.Unmarshal(message, &wsMsg); err == nil {
			if c.consumeUpdateStreamMetadata(stage, wsMsg) {
				continue
			}
			// Reply frames never become agent events, including late replies
			// for requests that already ended. Agent error events have no
			// request ID and still fall through to event decoding.
			if c.handleStreamReplyFrame(&wsMsg) {
				continue
			}

			// This is an MCP request - dispatch it
			if wsMsg.Type == ws.MessageTypeRequest {
				sessionID, pendingID := extractMCPRequestCorrelation(wsMsg.Payload)
				c.logger.Info("received MCP request from agent stream",
					zap.String("request_id", wsMsg.ID),
					zap.String("action", wsMsg.Action),
					zap.String("session_id", sessionID),
					zap.String("pending_id", pendingID))
				nativeQuestions.start(ctx, &wsMsg, func(ctx context.Context) {
					c.dispatchMCPRequest(ctx, wsMsg, mcpHandler, writeMessage)
				})
				continue
			}
		}

		// Not a ws.Message request/response, parse as agent event
		var event AgentEvent
		if err := json.Unmarshal(message, &event); err != nil {
			c.logger.Warn("failed to parse agent event", zap.Error(err))
			continue
		}
		if event.Type == streams.EventTypeSessionModels {
			// Keep the snapshot on the client as well as in the lifecycle
			// callback. A staged replacement client has no published execution
			// state yet, so its asynchronous catalog must remain available to the
			// bounded startup-policy wait.
			c.setLastSessionModelState(&streams.SessionModelState{
				SessionID:                 event.SessionID,
				CurrentModelID:            event.CurrentModelID,
				Models:                    event.SessionModels,
				ConfigOptions:             event.ConfigOptions,
				SessionSettingsGeneration: event.SessionSettingsGeneration,
				ConfigOptionsComplete:     eventDataBool(event.Data, streams.ConfigOptionsCompleteKey),
				VerifiedConfigOptionIDs:   event.VerifiedConfigOptionIDs,
				ConfigOptionsSettled:      eventDataBool(event.Data, "config_options_settled"),
				ConfigOptionsDisplayOnly:  eventDataBool(event.Data, streams.ConfigOptionsDisplayOnlyKey),
			})
		}

		tracing.TraceAgentEvent(ctx, event.Type, event.SessionID, c.executionID, message)
		stage.recordRead()
		// Hand off to the ordered worker rather than running handler inline.
		// A full bounded queue closes the stream so retained events can be
		// replayed instead of growing process memory without limit.
		if !events.enqueue(event) {
			lastErr = errAgentEventQueueFull
			return
		}
	}
}

// dispatchAgentEvents runs the agent-event handler sequentially for every event
// pushed onto the queue, preserving arrival order. It is the single consumer of
// the queue; readUpdatesStream closes the queue on teardown and waits on
// workerDone so an in-flight handler finishes before disconnect is signaled.
func (c *Client) dispatchAgentEvents(handler func(AgentEvent), events *agentEventQueue, done chan<- struct{}, stage *updateStreamStage) {
	defer close(done)
	for {
		event, ok := events.dequeue()
		if !ok {
			return
		}
		handler(event)
		stage.recordHandled()
	}
}

// agentEventQueue is a bounded FIFO queue decoupling the stream read loop
// (producer) from the ordered event-dispatch worker (consumer). enqueue never
// blocks, so a full queue closes the stream instead of starving response-frame
// delivery. A single-slot notify channel wakes the worker without accumulating
// a signal per event.
type agentEventQueue struct {
	mu        sync.Mutex
	items     []queuedAgentEvent
	bytes     int
	limit     int
	byteLimit int
	notify    chan struct{}
	closed    bool
}

const maxAgentEventQueueItems = 4096
const maxAgentEventQueueBytes = int(deliverylimits.BackendDispatchQueueBytes)

// ErrAgentEventQueueFull indicates that the bounded reader-side event queue
// could not accept another event. Durable callers reconnect from their
// committed cursor; legacy callers must surface an uncertain outcome.
var ErrAgentEventQueueFull = errors.New("agent event dispatch queue is full")

// Keep the package-local name for tests and older callers inside this package.
var errAgentEventQueueFull = ErrAgentEventQueueFull

type queuedAgentEvent struct {
	event AgentEvent
	bytes int
}

func newAgentEventQueue() *agentEventQueue {
	return &agentEventQueue{
		limit:     maxAgentEventQueueItems,
		byteLimit: maxAgentEventQueueBytes,
		notify:    make(chan struct{}, 1),
	}
}

// enqueue appends an event and wakes the worker. It is a no-op after close.
func (q *agentEventQueue) enqueue(event AgentEvent) bool {
	payload, err := json.Marshal(event)
	if err != nil {
		return false
	}
	eventBytes := len(payload)
	q.mu.Lock()
	if q.closed || len(q.items) >= q.limit || q.bytes+eventBytes > q.byteLimit {
		q.mu.Unlock()
		return false
	}
	q.items = append(q.items, queuedAgentEvent{event: event, bytes: eventBytes})
	q.bytes += eventBytes
	q.mu.Unlock()
	select {
	case q.notify <- struct{}{}:
	default:
	}
	return true
}

// close marks the queue closed and wakes the worker so it can drain any
// remaining items and then exit.
func (q *agentEventQueue) close() {
	q.mu.Lock()
	q.closed = true
	q.mu.Unlock()
	select {
	case q.notify <- struct{}{}:
	default:
	}
}

// dequeue returns the next event in FIFO order, blocking until one is available.
// It reports ok=false only once the queue is closed AND fully drained, so a
// close never discards already-enqueued events.
func (q *agentEventQueue) dequeue() (AgentEvent, bool) {
	for {
		q.mu.Lock()
		if len(q.items) > 0 {
			queued := q.items[0]
			// Zero the vacated slot before advancing so the evicted event's
			// maps/slices/pointer fields (tool-call payloads can be large)
			// become collectable now, not only when the whole backing array is
			// freed at stream shutdown.
			q.items[0] = queuedAgentEvent{}
			q.items = q.items[1:]
			q.bytes -= queued.bytes
			q.mu.Unlock()
			return queued.event, true
		}
		if q.closed {
			q.mu.Unlock()
			return AgentEvent{}, false
		}
		q.mu.Unlock()
		<-q.notify
	}
}

// dispatchMCPRequest handles an incoming MCP request message, dispatches it to the handler,
// and writes the response back over the stream.
func (c *Client) dispatchMCPRequest(ctx context.Context, msg ws.Message, mcpHandler MCPHandler, writeMessage func([]byte) error) {
	start := time.Now()
	sessionID, pendingID := extractMCPRequestCorrelation(msg.Payload)
	ctx, span := tracing.TraceMCPDispatch(ctx, msg.Action, msg.ID, c.executionID)
	defer span.End()

	c.logger.Debug("dispatching MCP request",
		zap.String("request_id", msg.ID),
		zap.String("action", msg.Action),
		zap.String("session_id", sessionID),
		zap.String("pending_id", pendingID))

	var resp *ws.Message
	var err error
	if mcpHandler == nil {
		err = errors.New("MCP handler is not configured")
	} else {
		resp, err = mcpHandler.Dispatch(ctx, &msg)
	}
	if err != nil {
		c.logger.Error("MCP dispatch error",
			zap.String("request_id", msg.ID),
			zap.String("action", msg.Action),
			zap.String("session_id", sessionID),
			zap.String("pending_id", pendingID),
			zap.Duration("duration", time.Since(start)),
			zap.Error(err))
		tracing.TraceMCPResponse(span, err)
		resp, _ = ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, err.Error(), nil)
	} else if resp == nil {
		err = errors.New("MCP handler returned no response")
		c.logger.Error("MCP dispatch returned no response",
			zap.String("request_id", msg.ID),
			zap.String("action", msg.Action),
			zap.String("session_id", sessionID),
			zap.String("pending_id", pendingID),
			zap.Duration("duration", time.Since(start)))
		tracing.TraceMCPResponse(span, err)
		resp, _ = ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, err.Error(), nil)
	} else {
		c.logger.Debug("MCP request dispatched",
			zap.String("request_id", msg.ID),
			zap.String("action", msg.Action),
			zap.String("session_id", sessionID),
			zap.String("pending_id", pendingID),
			zap.Bool("has_response", resp != nil),
			zap.Duration("duration", time.Since(start)))
		tracing.TraceMCPResponse(span, nil)
	}
	if resp != nil {
		data, err := json.Marshal(resp)
		if err != nil {
			c.logger.Error("failed to marshal MCP response",
				zap.String("request_id", msg.ID),
				zap.String("action", msg.Action),
				zap.String("session_id", sessionID),
				zap.String("pending_id", pendingID),
				zap.Error(err))
			return
		}
		writeStarted := time.Now()
		if err := writeMessage(data); err != nil {
			c.logger.Warn("failed to write MCP response",
				zap.String("request_id", msg.ID),
				zap.String("action", msg.Action),
				zap.String("session_id", sessionID),
				zap.String("pending_id", pendingID),
				zap.Int("response_bytes", len(data)),
				zap.Duration("write_duration", time.Since(writeStarted)),
				zap.Error(err))
			return
		}
		c.logger.Debug("wrote MCP response to agent stream",
			zap.String("request_id", msg.ID),
			zap.String("action", msg.Action),
			zap.String("session_id", sessionID),
			zap.String("pending_id", pendingID),
			zap.String("response_type", string(resp.Type)),
			zap.Int("response_bytes", len(data)),
			zap.Duration("write_duration", time.Since(writeStarted)),
			zap.Duration("total_duration", time.Since(start)))
	}
}

func extractMCPRequestCorrelation(payload json.RawMessage) (sessionID string, pendingID string) {
	if len(payload) == 0 {
		return "", ""
	}

	var payloadMap map[string]interface{}
	if err := json.Unmarshal(payload, &payloadMap); err != nil {
		return "", ""
	}

	if v, ok := payloadMap["session_id"].(string); ok {
		sessionID = v
	}
	if v, ok := payloadMap["pending_id"].(string); ok {
		pendingID = v
	}
	return sessionID, pendingID
}

func eventDataBool(data map[string]any, key string) bool {
	value, ok := data[key].(bool)
	return ok && value
}

// CloseUpdatesStream closes the agent events stream connection.
func (c *Client) CloseUpdatesStream() {
	c.mu.Lock()
	cleanup, conn := c.takeUpdatesStreamLocked()
	c.mu.Unlock()
	closeUpdatesStream(cleanup, conn)
}

// CancelResponse is the response from the agentctl cancel endpoint.
type CancelResponse struct {
	Success                          bool   `json:"success"`
	Error                            string `json:"error,omitempty"`
	NotAcknowledged                  bool   `json:"not_acknowledged,omitempty"`
	NativeInterruptionConfirmed      bool   `json:"native_interruption_confirmed,omitempty"`
	ProviderTurnEndEvidenceSupported bool   `json:"provider_turn_end_evidence_supported,omitempty"`
}

// CancelEvidence distinguishes a successful cancel request from evidence that
// the provider can report an explicit turn end or confirmed native interrupt.
type CancelEvidence struct {
	NativeInterruptionConfirmed      bool
	ProviderTurnEndEvidenceSupported bool
}

// Cancel interrupts the current agent turn via the agent WebSocket stream.
func (c *Client) Cancel(ctx context.Context) error {
	_, err := c.CancelWithEvidence(ctx)
	return err
}

// CancelWithEvidence returns provider evidence capabilities from the same
// request that attempts cancellation.
func (c *Client) CancelWithEvidence(ctx context.Context) (CancelEvidence, error) {
	c.notifyPromptCancel()
	resp, err := c.sendStreamRequest(ctx, "agent.cancel", nil)
	if err != nil {
		return CancelEvidence{}, fmt.Errorf("cancel request failed: %w", err)
	}

	if resp.Type == ws.MessageTypeError {
		var errPayload ws.ErrorPayload
		if err := resp.ParsePayload(&errPayload); err != nil {
			return CancelEvidence{}, fmt.Errorf("cancel failed: unable to parse error")
		}
		return CancelEvidence{}, fmt.Errorf("cancel failed: %s", errPayload.Message)
	}

	var result CancelResponse
	if err := resp.ParsePayload(&result); err != nil {
		return CancelEvidence{}, fmt.Errorf("failed to parse cancel response: %w", err)
	}
	evidence := CancelEvidence{
		NativeInterruptionConfirmed:      result.Success && result.NativeInterruptionConfirmed,
		ProviderTurnEndEvidenceSupported: result.ProviderTurnEndEvidenceSupported,
	}
	if !result.Success {
		if result.NotAcknowledged {
			return evidence, fmt.Errorf("%w: %s", ErrTurnCancelNotAcknowledged, result.Error)
		}
		return evidence, fmt.Errorf("cancel failed: %s", result.Error)
	}
	return evidence, nil
}

// BlockBackgroundRequests refuses later permission requests and questions from
// the background subagents running now, until the next prompt.
func (c *Client) BlockBackgroundRequests(ctx context.Context) error {
	resp, err := c.sendStreamRequest(ctx, "agent.background.block_requests", nil)
	if err != nil {
		return fmt.Errorf("block background requests failed: %w", err)
	}
	if resp.Type == ws.MessageTypeError {
		var payload ws.ErrorPayload
		if err := resp.ParsePayload(&payload); err != nil {
			return errors.New("block background requests failed: unable to parse error")
		}
		return fmt.Errorf("block background requests failed: %s", payload.Message)
	}
	return nil
}

// GetAgentStderr returns recent stderr lines from the agent process via the agent WebSocket stream.
func (c *Client) GetAgentStderr(ctx context.Context) ([]string, error) {
	resp, err := c.sendStreamRequest(ctx, "agent.stderr", nil)
	if err != nil {
		return nil, fmt.Errorf("agent stderr request failed: %w", err)
	}

	if resp.Type == ws.MessageTypeError {
		var errPayload ws.ErrorPayload
		if err := resp.ParsePayload(&errPayload); err != nil {
			return nil, fmt.Errorf("agent stderr failed: unable to parse error")
		}
		return nil, fmt.Errorf("agent stderr failed: %s", errPayload.Message)
	}

	var result struct {
		Lines []string `json:"lines"`
	}
	if err := resp.ParsePayload(&result); err != nil {
		return nil, fmt.Errorf("failed to parse agent stderr response: %w", err)
	}
	return result.Lines, nil
}

// RespondToPermission sends a response to a permission request via the agent WebSocket stream.
func (c *Client) RespondToPermission(ctx context.Context, pendingID, optionID string, cancelled bool) error {
	payload := PermissionRespondRequest{
		PendingID: pendingID,
		OptionID:  optionID,
		Cancelled: cancelled,
	}

	resp, err := c.sendStreamRequest(ctx, "agent.permissions.respond", payload)
	if err != nil {
		return fmt.Errorf("permission response request failed: %w", err)
	}

	if resp.Type == ws.MessageTypeError {
		var errPayload ws.ErrorPayload
		if err := resp.ParsePayload(&errPayload); err != nil {
			return fmt.Errorf("permission response failed: unable to parse error")
		}
		return fmt.Errorf("permission response failed: %s", errPayload.Message)
	}

	var result PermissionRespondResponse
	if err := resp.ParsePayload(&result); err != nil {
		return fmt.Errorf("failed to parse permission response: %w", err)
	}
	if !result.Success {
		return fmt.Errorf("permission response failed: %s", result.Error)
	}
	return nil
}

// ListPendingPermissions returns safe snapshots from the live agent process.
func (c *Client) ListPendingPermissions(ctx context.Context) ([]PendingAgentPermission, error) {
	resp, err := c.sendStreamRequest(ctx, "agent.permissions.list", nil)
	if err != nil {
		return nil, fmt.Errorf("permission list request failed: %w", err)
	}
	if resp.Type == ws.MessageTypeError {
		return nil, permissionOperationError(resp, "permission list failed")
	}
	var result streams.PermissionListResponse
	if err := resp.ParsePayload(&result); err != nil {
		return nil, fmt.Errorf("failed to parse permission list response: %w", err)
	}
	return result.Permissions, nil
}

// ResolvePermission selects one exact provider-offered option on one exact
// request generation.
func (c *Client) ResolvePermission(ctx context.Context, requestID, pendingID, optionID string) (*PermissionResolveResponse, error) {
	payload := streams.PermissionResolveRequest{
		RequestID: requestID,
		PendingID: pendingID,
		OptionID:  optionID,
	}
	resp, err := c.sendStreamRequest(ctx, "agent.permissions.resolve", payload)
	if err != nil {
		return nil, fmt.Errorf("permission resolution request failed: %w", err)
	}
	if resp.Type == ws.MessageTypeError {
		return nil, permissionOperationError(resp, "permission resolution failed")
	}
	var result PermissionResolveResponse
	if err := resp.ParsePayload(&result); err != nil {
		return nil, fmt.Errorf("failed to parse permission resolution response: %w", err)
	}
	return &result, nil
}

// CancelPermission dismisses one exact live request generation for internal UI
// compatibility. External MCP callers are not given this operation.
func (c *Client) CancelPermission(ctx context.Context, requestID, pendingID string) (*PermissionCancelResponse, error) {
	payload := streams.PermissionCancelRequest{RequestID: requestID, PendingID: pendingID}
	resp, err := c.sendStreamRequest(ctx, "agent.permissions.cancel", payload)
	if err != nil {
		return nil, fmt.Errorf("permission cancellation request failed: %w", err)
	}
	if resp.Type == ws.MessageTypeError {
		return nil, permissionOperationError(resp, "permission cancellation failed")
	}
	var result PermissionCancelResponse
	if err := resp.ParsePayload(&result); err != nil {
		return nil, fmt.Errorf("failed to parse permission cancellation response: %w", err)
	}
	return &result, nil
}

func permissionOperationError(resp *ws.Message, fallback string) error {
	var payload ws.ErrorPayload
	if err := resp.ParsePayload(&payload); err != nil {
		return fmt.Errorf("%s: unable to parse error", fallback)
	}
	code, _ := payload.Details["permission_code"].(string)
	if code == "" {
		code = payload.Code
	}
	message := payload.Message
	if message == "" {
		message = fallback
	}
	return &PermissionOperationError{Code: code, Message: message}
}
