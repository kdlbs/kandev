package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	taskcontract "github.com/kandev/kandev/internal/task/contract"
	ws "github.com/kandev/kandev/pkg/websocket"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"go.uber.org/zap"
)

// toolKeepAliveInterval controls progress notifications during every Kandev
// tool call. Managed defaults keep it below client idle deadlines. Tests can
// shorten it for fast transport tests.
var toolKeepAliveInterval = 15 * time.Second

// toolKeepAliveSendTimeout bounds one progress notification send.
const toolKeepAliveSendTimeout = 5 * time.Second

// Argument-name constants used across the ask_user_question_kandev handler.
// Pulled out so goconst stays happy and renames stay safe.
const (
	promptArg            = "prompt"
	questionsArg         = "questions"
	optionsArg           = "options"
	allowCustomTextArg   = "allow_custom_text"
	instructionsArg      = "instructions"
	idArg                = "id"
	titleArg             = "title"
	labelArg             = "label"
	descriptionArg       = "description"
	optionIDFieldName    = "option_id"
	questionIDFieldKey   = "question_id"
	answeredFieldKey     = "answered"
	rejectedFieldKey     = "rejected"
	documentArg          = "document"
	messageArg           = "message"
	autopilotArg         = "autopilot"
	contextParagraphsArg = "context_paragraphs"
	objType              = "object"
	propsKey             = "properties"
	reqKey               = "required"
	typeKey              = "type"
	stringType           = "string"
	retryKeyArg          = "retry_key"
	agentProfileIDArg    = "agent_profile_id"
)

// transportRequestIDMetaKey is the Kandev-private `_meta` key under which the
// BeforeCallTool hook records the agent's JSON-RPC request id. mcp-go hands the
// id to hooks but not to tool handlers, so the hook stamps it onto the request
// the handler receives.
const transportRequestIDMetaKey = "kandev.transport_request_id"

// stampTransportRequestID records the JSON-RPC request id on the call request
// so handlers can build a retry-stable identity. RequestId.String() renders
// numeric and string ids deterministically regardless of JSON decoding.
func stampTransportRequestID(request *mcp.CallToolRequest, id any) {
	if request == nil || id == nil {
		return
	}
	if request.Params.Meta == nil {
		request.Params.Meta = &mcp.Meta{}
	}
	if request.Params.Meta.AdditionalFields == nil {
		request.Params.Meta.AdditionalFields = map[string]any{}
	}
	request.Params.Meta.AdditionalFields[transportRequestIDMetaKey] = mcp.NewRequestId(id).String()
}

// clarificationRetryKey identifies one agent tool call across exact transport
// retries: the MCP connection (client session) plus the JSON-RPC request id the
// agent chose. JSON-RPC ids restart on every new connection, so the connection
// scope keeps two different calls from aliasing each other. Empty when either
// component is unavailable, which leaves the backend on its random identity.
func clarificationRetryKey(ctx context.Context, req mcp.CallToolRequest) string {
	connectionID := mcpConnectionID(ctx)
	if connectionID == "" || req.Params.Meta == nil {
		return ""
	}
	requestID, _ := req.Params.Meta.AdditionalFields[transportRequestIDMetaKey].(string)
	if requestID == "" {
		return ""
	}
	return connectionID + "/" + requestID
}

func moveTaskEntryOptionsToolOption() mcp.ToolOption {
	return mcp.WithObject("entry_options",
		mcp.Description("Overrides for one step change. Omit if the target does not start an agent on entry."),
		mcp.Properties(map[string]any{
			"reset_context": map[string]any{
				typeKey:        "boolean",
				descriptionArg: "Reset the target session context before on_enter actions.",
			},
			instructionsArg: map[string]any{
				typeKey:        stringType,
				descriptionArg: "Append instructions to the target step prompt for this entry.",
			},
			"skip_step_prompt": map[string]any{
				typeKey:        "boolean",
				descriptionArg: "Skip the step prompt and task-description fallback. Start with instructions alone, or land idle if they are absent.",
			},
		}),
	)
}

func (s *Server) listWorkspacesHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		// Backend returns {workspaces: [...], total: N}
		var result map[string]interface{}
		if err := s.backend.RequestPayload(ctx, ws.ActionMCPListWorkspaces, nil, &result); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		data, _ := json.MarshalIndent(result, "", "  ")
		return mcp.NewToolResultText(string(data)), nil
	}
}

func (s *Server) getDiagnosticBundleHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		source, err := req.RequireString("source")
		if err != nil || (source != "backend" && source != "frontend" && source != "all") {
			return mcp.NewToolResultError("source must be backend, frontend, or all"), nil
		}
		payload := map[string]string{
			"source": source, "task_id": s.taskID, "session_id": s.sessionID,
		}
		var result map[string]interface{}
		if err := s.backend.RequestPayload(
			ctx, ws.ActionMCPGetDiagnosticBundle, payload, &result,
		); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		data, _ := json.MarshalIndent(result, "", "  ")
		return mcp.NewToolResultText(string(data)), nil
	}
}

func (s *Server) listWorkflowsHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		workspaceID, err := req.RequireString("workspace_id")
		if err != nil {
			return mcp.NewToolResultError("workspace_id is required"), nil
		}
		payload := map[string]string{"workspace_id": workspaceID}
		// Backend returns {workflows: [...], total: N}
		var result map[string]interface{}
		if err := s.backend.RequestPayload(ctx, ws.ActionMCPListWorkflows, payload, &result); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		data, _ := json.MarshalIndent(result, "", "  ")
		return mcp.NewToolResultText(string(data)), nil
	}
}

func (s *Server) listRepositoriesHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		workspaceID, err := req.RequireString("workspace_id")
		if err != nil {
			return mcp.NewToolResultError("workspace_id is required"), nil
		}
		payload := map[string]string{"workspace_id": workspaceID}
		// Backend returns {repositories: [...], total: N}
		var result map[string]interface{}
		if err := s.backend.RequestPayload(ctx, ws.ActionMCPListRepositories, payload, &result); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		data, _ := json.MarshalIndent(result, "", "  ")
		return mcp.NewToolResultText(string(data)), nil
	}
}

func (s *Server) listWorkflowStepsHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		workflowID, err := req.RequireString("workflow_id")
		if err != nil {
			return mcp.NewToolResultError("workflow_id is required"), nil
		}
		payload := map[string]string{"workflow_id": workflowID}
		// Backend returns {workflow_steps: [...], total: N}
		var result map[string]interface{}
		if err := s.backend.RequestPayload(ctx, ws.ActionMCPListWorkflowSteps, payload, &result); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		data, _ := json.MarshalIndent(result, "", "  ")
		return mcp.NewToolResultText(string(data)), nil
	}
}

func (s *Server) listTasksHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		workflowID, err := req.RequireString("workflow_id")
		if err != nil {
			return mcp.NewToolResultError("workflow_id is required"), nil
		}
		payload := map[string]string{"workflow_id": workflowID}
		// Backend returns {tasks: [...], total: N}
		var result map[string]interface{}
		if err := s.backend.RequestPayload(ctx, ws.ActionMCPListTasks, payload, &result); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		data, _ := json.MarshalIndent(result, "", "  ")
		return mcp.NewToolResultText(string(data)), nil
	}
}

func addCreateTaskRepositories(req mcp.CallToolRequest, payload map[string]any) error {
	args := req.GetArguments()
	if repositories, ok := args["repositories"]; ok {
		for _, key := range []string{"repository_id", "local_path", "repository_url", "base_branch"} {
			if _, present := args[key]; present {
				return fmt.Errorf("repositories cannot be combined with %s", key)
			}
		}
		payload["repositories"] = repositories
		return nil
	}

	repositoryID := req.GetString("repository_id", "")
	localPath := req.GetString("local_path", "")
	repositoryURL := req.GetString("repository_url", "")
	baseBranch := req.GetString("base_branch", "")
	hasRepo := repositoryID != "" || localPath != "" || repositoryURL != ""
	if hasRepo {
		repo := map[string]string{}
		if repositoryID != "" {
			repo["repository_id"] = repositoryID
		}
		if localPath != "" {
			repo["local_path"] = localPath
		}
		if repositoryURL != "" {
			repo["github_url"] = repositoryURL
		}
		if baseBranch != "" {
			repo["base_branch"] = baseBranch
		}
		payload["repositories"] = []map[string]string{repo}
	} else if baseBranch != "" {
		payload["base_branch"] = baseBranch
	}
	return nil
}

func (s *Server) createTaskHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		title, err := req.RequireString("title")
		if err != nil {
			return mcp.NewToolResultError("title is required"), nil
		}

		parentID := req.GetString("parent_id", "")
		parentIsSelf := false
		if parentID == "self" {
			if s.taskID == "" {
				return mcp.NewToolResultError("cannot use 'self' as parent_id: no current task context"), nil
			}
			parentID = s.taskID
			parentIsSelf = true
		}
		workspaceID := req.GetString("workspace_id", "")
		workflowID := req.GetString("workflow_id", "")
		workflowStepID := req.GetString("workflow_step_id", "")

		// Default start_agent to true if not provided
		startAgent := true
		if args := req.GetArguments(); args["start_agent"] != nil {
			if v, ok := args["start_agent"].(bool); ok {
				startAgent = v
			}
		}

		payload := map[string]interface{}{
			"parent_id":           parentID,
			"workspace_id":        workspaceID,
			"workflow_id":         workflowID,
			"workflow_step_id":    workflowStepID,
			"workspace_mode":      req.GetString("workspace_mode", ""),
			"title":               title,
			"description":         req.GetString("prompt", ""),
			autopilotArg:          req.GetBool(autopilotArg, false),
			agentProfileIDArg:     req.GetString(agentProfileIDArg, ""),
			"executor_profile_id": req.GetString("executor_profile_id", ""),
			"source_task_id":      s.taskID,
			"start_agent":         startAgent,
		}
		if priority := req.GetString("priority", ""); priority != "" {
			payload["priority"] = priority
		}
		if s.sessionID != "" && s.taskID != "" {
			payload["source_session_id"] = s.sessionID
		}
		if parentIsSelf {
			// This is an internal server-owned intent marker. The backend still
			// authenticates the current session and verifies that parent_id is
			// the authenticated caller task before applying self placement.
			payload["parent_is_self"] = true
		}
		if externalID := req.GetString("external_id", ""); externalID != "" {
			payload["external_id"] = externalID
		}

		// Dependency edges declared at create time. The handler already read
		// blocked_by from its payload before this feature, but the tool schema
		// never declared the parameter, so no agent could reach it.
		if blockedBy := stringArrayArg(req, "blocked_by"); len(blockedBy) > 0 {
			payload["blocked_by"] = blockedBy
		}
		if relatedTaskIDs := stringArrayArg(req, "related_task_ids"); len(relatedTaskIDs) > 0 {
			payload["related_task_ids"] = relatedTaskIDs
		}
		// Omitted means "derive": with blocked_by set, a start request becomes a
		// start-when-unblocked intent. start_agent defaults to true and agents
		// pass it by habit, so deriving is what makes an agent-built chain run in
		// order instead of launching every step at once.
		if args := req.GetArguments(); args["start_when_unblocked"] != nil {
			if v, ok := args["start_when_unblocked"].(bool); ok {
				payload["start_when_unblocked"] = v
			}
		}

		if err := addCreateTaskRepositories(req, payload); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		var result map[string]interface{}
		if err := s.backend.RequestPayload(ctx, ws.ActionMCPCreateTask, payload, &result); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		// The created task's description is the prompt this call just sent;
		// echoing it back only duplicates it in the caller's context.
		delete(result, descriptionArg)
		data, _ := json.MarshalIndent(result, "", "  ")
		return mcp.NewToolResultText(string(data)), nil
	}
}

func (s *Server) updateTaskHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		taskID, err := req.RequireString("task_id")
		if err != nil {
			return mcp.NewToolResultError("task_id is required"), nil
		}
		payload := map[string]interface{}{"task_id": taskID}
		if title := req.GetString("title", ""); title != "" {
			payload["title"] = title
		}
		if desc := req.GetString("description", ""); desc != "" {
			payload["description"] = desc
		}
		if priority := req.GetString("priority", ""); priority != "" {
			payload["priority"] = priority
		}
		if state := req.GetString("state", ""); state != "" {
			payload["state"] = state
		}
		if launchPrompt := req.GetString("deferred_launch_prompt", ""); launchPrompt != "" {
			payload["deferred_launch_prompt"] = launchPrompt
		}
		var result map[string]interface{}
		if err := s.backend.RequestPayload(ctx, ws.ActionMCPUpdateTask, payload, &result); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		// A write tool confirms the write; it is not a way to read a task's
		// prose back. The description is either what this call just sent or
		// unrelated to it — echoing it costs the caller thousands of tokens
		// either way. Read it deliberately via list_related_tasks_kandev.
		delete(result, descriptionArg)
		data, _ := json.MarshalIndent(result, "", "  ")
		return mcp.NewToolResultText(string(data)), nil
	}
}

func (s *Server) manageTaskChangeRequestHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		operation, err := req.RequireString("operation")
		if err != nil || (operation != "link" && operation != "unlink" && operation != "replace") {
			return mcp.NewToolResultError("operation must be link, unlink, or replace"), nil
		}
		arguments := req.GetArguments()
		observation, errMsg := validateManageTaskChangeRequestArguments(operation, arguments, s.taskID)
		if errMsg != "" {
			return mcp.NewToolResultError(errMsg), nil
		}
		payload := map[string]interface{}{
			"operation":      operation,
			"caller_task_id": s.taskID,
		}
		if rawTaskID, ok := arguments[mcpKeyTaskID]; ok {
			taskID, valid := rawTaskID.(string)
			if !valid || strings.TrimSpace(taskID) == "" {
				return mcp.NewToolResultError("task_id must be a non-empty string"), nil
			}
			payload[mcpKeyTaskID] = taskID
		} else if !observation {
			return mcp.NewToolResultError("task_id is required"), nil
		}
		keys := []string{"provider", "repository_id", "number", "old_provider", "old_repository_id", "old_number"}
		if observation {
			keys = []string{"url", "association_mode"}
		} else if errMsg := validateChangeRequestOldIdentity(operation, arguments); errMsg != "" {
			return mcp.NewToolResultError(errMsg), nil
		}
		for _, key := range keys {
			if value, ok := arguments[key]; ok {
				payload[key] = value
			}
		}
		var result map[string]interface{}
		if err := s.backend.RequestPayload(ctx, ws.ActionMCPManageTaskChangeRequest, payload, &result); err != nil {
			return backendToolError(err), nil
		}
		data, _ := json.MarshalIndent(result, "", "  ")
		return mcp.NewToolResultText(string(data)), nil
	}
}

// validateManageTaskChangeRequestArguments enforces the explicit identity
// contract and the distinct observation URL link-only input before backend
// dispatch. It reports whether the request is an observation link.
func validateManageTaskChangeRequestArguments(
	operation string, arguments map[string]interface{}, callerTaskID string,
) (bool, string) {
	_, hasMode := arguments["association_mode"]
	_, hasURL := arguments["url"]
	if !hasMode && !hasURL {
		return false, validateExplicitChangeRequestIdentity(arguments)
	}
	if operation != "link" {
		return false, "association_mode observation and url are only valid for link"
	}
	if errMsg := validateObservationAssociationMode(arguments); errMsg != "" {
		return false, errMsg
	}
	if errMsg := validateObservationURL(arguments); errMsg != "" {
		return false, errMsg
	}
	if errMsg := validateObservationExcludedFields(arguments); errMsg != "" {
		return false, errMsg
	}
	if errMsg := validateObservationTaskID(arguments, callerTaskID); errMsg != "" {
		return false, errMsg
	}
	return true, ""
}

func validateObservationAssociationMode(arguments map[string]interface{}) string {
	mode, ok := arguments["association_mode"].(string)
	if !ok || mode != "observation" {
		return "association_mode must be observation"
	}
	return ""
}

func validateObservationURL(arguments map[string]interface{}) string {
	urlText, ok := arguments["url"].(string)
	if !ok || strings.TrimSpace(urlText) == "" {
		return "url must be a non-empty string"
	}
	return ""
}

func validateObservationExcludedFields(arguments map[string]interface{}) string {
	for _, key := range []string{
		"provider", "repository_id", "number", "old_provider", "old_repository_id", "old_number",
	} {
		if _, present := arguments[key]; present {
			return "observation links must not include provider, repository_id, number, or old identity fields"
		}
	}
	return ""
}

func validateObservationTaskID(arguments map[string]interface{}, callerTaskID string) string {
	rawTaskID, present := arguments[mcpKeyTaskID]
	if !present {
		return ""
	}
	taskID, ok := rawTaskID.(string)
	if !ok || strings.TrimSpace(taskID) == "" {
		return "task_id must be a non-empty string"
	}
	if callerTaskID != "" && taskID != callerTaskID {
		return "observation links must target the calling task"
	}
	return ""
}

func validateExplicitChangeRequestIdentity(arguments map[string]interface{}) string {
	for _, key := range []string{mcpKeyTaskID, "provider", "repository_id"} {
		value, ok := arguments[key]
		text, valid := value.(string)
		if !ok || !valid || strings.TrimSpace(text) == "" {
			return key + " is required"
		}
	}
	if _, ok := arguments["number"]; !ok {
		return "number is required"
	}
	return ""
}

func (s *Server) getTaskChangeRequestsHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, _ mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var result map[string]interface{}
		if err := s.backend.RequestPayload(
			ctx, ws.ActionMCPGetTaskChangeRequests, map[string]interface{}{"task_id": s.taskID}, &result,
		); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		data, _ := json.MarshalIndent(result, "", "  ")
		return mcp.NewToolResultText(string(data)), nil
	}
}

func (s *Server) updateTaskChangeRequestAutomationHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args := req.GetArguments()
		if errMsg := validateChangeRequestAutomationTarget(args); errMsg != "" {
			return mcp.NewToolResultError(errMsg), nil
		}
		payload := make(map[string]interface{}, 2)
		for _, key := range []string{"target", "patch"} {
			if value, ok := args[key]; ok {
				payload[key] = value
			}
		}
		var result map[string]interface{}
		if err := s.backend.RequestPayload(ctx, ws.ActionMCPUpdateTaskChangeRequestAutomation, payload, &result); err != nil {
			return taskChangeRequestAutomationToolError(err), nil
		}
		data, _ := json.MarshalIndent(result, "", "  ")
		return mcp.NewToolResultText(string(data)), nil
	}
}

func backendToolError(err error) *mcp.CallToolResult {
	var backendErr *BackendError
	if !errors.As(err, &backendErr) || backendErr.Details == nil {
		return mcp.NewToolResultError(err.Error())
	}
	data, marshalErr := json.MarshalIndent(backendErr.Details, "", "  ")
	if marshalErr != nil {
		return mcp.NewToolResultError(err.Error())
	}
	result := mcp.NewToolResultStructured(backendErr.Details, string(data))
	result.IsError = true
	return result
}

func (s *Server) subscriptionToolHandler(action string) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var result map[string]interface{}
		args := cloneArguments(req.GetArguments())
		if args == nil {
			args = map[string]interface{}{}
		}
		if err := s.backend.RequestPayload(ctx, action, args, &result); err != nil {
			return backendToolError(err), nil
		}
		data, err := json.Marshal(result)
		if err != nil {
			return mcp.NewToolResultError("failed to encode subscription response"), nil
		}
		return mcp.NewToolResultText(string(data)), nil
	}
}

func taskChangeRequestAutomationToolError(err error) *mcp.CallToolResult {
	return backendToolError(err)
}

// validateChangeRequestOldIdentity enforces the operation/old-identity
// exclusivity the portable schema can no longer express: link and unlink reject
// any old identity field, replace requires all three. It names the violated
// constraint without echoing argument values.
func validateChangeRequestOldIdentity(operation string, args map[string]interface{}) string {
	oldFields := []string{"old_provider", "old_repository_id", "old_number"}
	if operation == "replace" {
		for _, key := range oldFields {
			if _, ok := args[key]; !ok {
				return "replace requires old_provider, old_repository_id, and old_number"
			}
		}
		return ""
	}
	for _, key := range oldFields {
		if _, ok := args[key]; ok {
			return "old_provider, old_repository_id, and old_number are only valid for replace"
		}
	}
	return ""
}

// validateChangeRequestAutomationTarget enforces the target scope exclusivity
// and the association prompt exclusion the portable schema can no longer
// express. An association target requires the change-request identity and
// rejects providers; a task target requires providers and rejects that
// identity; an association target cannot carry auto_fix_prompt_override.
func validateChangeRequestAutomationTarget(args map[string]interface{}) string {
	target, ok := args["target"].(map[string]interface{})
	if !ok {
		return ""
	}
	identityFields := []string{"provider", "repository_id", "number"}
	switch target["scope"] {
	case "association":
		for _, key := range identityFields {
			if _, present := target[key]; !present {
				return "an association target requires provider, repository_id, and number"
			}
		}
		if _, present := target["providers"]; present {
			return "providers is only valid for a task target"
		}
		if patch, ok := args["patch"].(map[string]interface{}); ok {
			if _, present := patch["auto_fix_prompt_override"]; present {
				return "auto_fix_prompt_override is only valid for a task target"
			}
		}
	case "task":
		if _, present := target["providers"]; !present {
			return "a task target requires a providers array"
		}
		for _, key := range identityFields {
			if _, present := target[key]; present {
				return "provider, repository_id, and number are only valid for an association target"
			}
		}
	}
	return ""
}

func (s *Server) reportTaskChangeRequestAutoFixOutcomeHandler() server.ToolHandlerFunc {
	return s.reportTaskAutoFixOutcomeHandler(ws.ActionMCPReportTaskChangeRequestAutoFixOutcome)
}

func (s *Server) reportTaskAutoFixOutcomeHandler(action string) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		outcome := strings.TrimSpace(req.GetString("outcome", ""))
		summary := strings.TrimSpace(req.GetString("summary", ""))
		if outcome != "action_taken" && outcome != "non_actionable" && outcome != "blocked" {
			return mcp.NewToolResultError("outcome must be action_taken, non_actionable, or blocked"), nil
		}
		if summary == "" {
			return mcp.NewToolResultError("summary is required"), nil
		}
		payload := map[string]interface{}{
			"task_id":    s.taskID,
			"session_id": s.sessionID,
			"outcome":    outcome,
			"summary":    summary,
		}
		var result map[string]interface{}
		if err := s.backend.RequestPayload(ctx, action, payload, &result); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		data, _ := json.MarshalIndent(result, "", "  ")
		return mcp.NewToolResultText(string(data)), nil
	}
}

func hasLifecyclePromptOverrideArgument(args map[string]interface{}) bool {
	for _, field := range []string{"review_prompt_override", "merged_prompt_override", "closed_prompt_override"} {
		if _, ok := args[field]; ok {
			return true
		}
	}
	return false
}

func removeLifecyclePromptFields(result map[string]interface{}) {
	for _, field := range []string{
		"review_prompt_override", "merged_prompt_override", "closed_prompt_override",
		"effective_review_prompt", "effective_merged_prompt", "effective_closed_prompt",
	} {
		delete(result, field)
	}
}

// mrAutomationToolError logs the underlying backend error (which may still
// carry database/GitLab-client detail forwarded from the dispatcher) and
// returns a stable, sanitized tool error to the MCP client.
func (s *Server) mrAutomationToolError(logMsg string, err error) (*mcp.CallToolResult, error) {
	s.logger.Error(logMsg, zap.Error(err))
	return mcp.NewToolResultError("failed to process MR automation request"), nil
}

// copyMRIdentityArgs copies the optional repository_id/project_path/mr_iid
// triple that scopes a patch to one linked MR. repository_id is frequently
// an empty string on self-managed hosts without a numeric project ID (R6),
// so presence in args — not non-emptiness — is what marks it as sent;
// copyOptionalStringArg's "empty means absent" rule would silently turn a
// complete-but-empty identity into a partial one and get it rejected.
func copyMRIdentityArgs(payload, args map[string]interface{}) error {
	for _, key := range []string{"repository_id", "project_path"} {
		if value, ok := args[key]; ok {
			if s, ok := value.(string); ok {
				payload[key] = s
			}
		}
	}
	if value, ok := args["mr_iid"].(float64); ok {
		if !isValidMRIID(value) {
			return fmt.Errorf("mr_iid must be a positive integer")
		}
		payload["mr_iid"] = int(value)
	}
	return nil
}

func isValidMRIID(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0) && value > 0 && math.Trunc(value) == value
}

func (s *Server) messageTaskHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		taskID, err := req.RequireString("task_id")
		if err != nil {
			return mcp.NewToolResultError("task_id is required"), nil
		}
		prompt, err := req.RequireString(promptArg)
		if err != nil {
			return mcp.NewToolResultError("prompt is required"), nil
		}
		// Inject sender attribution from the server's own task/session so the
		// receiving task can identify who sent the message. The backend rejects
		// the request if sender_task_id is missing or matches the target task.
		payload := map[string]interface{}{
			"task_id":           taskID,
			promptArg:           prompt,
			"sender_task_id":    s.taskID,
			"sender_session_id": s.sessionID,
		}
		copyOptionalStringArg(payload, req, "delivery_mode")
		copyOptionalStringArg(payload, req, "session_id")
		copyOptionalStringArg(payload, req, "reply_to_question_id")
		copyOptionalStringArg(payload, req, "operation_id")
		if args := req.GetArguments(); args != nil {
			if workflowMessage, ok := args["workflow_message"]; ok && workflowMessage != nil {
				payload["workflow_message"] = workflowMessage
			}
		}
		var result map[string]interface{}
		if err := s.backend.RequestPayload(ctx, ws.ActionMCPMessageTask, payload, &result); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		data, _ := json.MarshalIndent(result, "", "  ")
		return mcp.NewToolResultText(string(data)), nil
	}
}

func (s *Server) stopTaskHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		taskID, err := req.RequireString(mcpKeyTaskID)
		if err != nil {
			return mcp.NewToolResultError("task_id is required"), nil
		}
		// Build a fresh payload so callers cannot override trusted sender
		// attribution or supply runtime-level session, reason, or force controls.
		payload := map[string]interface{}{
			mcpKeyTaskID:     taskID,
			"sender_task_id": s.taskID,
		}
		var result map[string]interface{}
		if err := s.backend.RequestPayload(ctx, ws.ActionMCPStopTask, payload, &result); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		data, _ := json.MarshalIndent(result, "", "  ")
		return mcp.NewToolResultText(string(data)), nil
	}
}

// spawnSessionHandler spawns an additional agent session on an existing task.
// task_id defaults to the server's own task; sender identity is injected so
// the spawned session can identify and reply to its spawner.
func (s *Server) spawnSessionHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		prompt, err := req.RequireString(promptArg)
		if err != nil {
			return mcp.NewToolResultError("prompt is required"), nil
		}
		taskID := req.GetString("task_id", s.taskID)
		if taskID == "" {
			return mcp.NewToolResultError("task_id is required (no current task in this context)"), nil
		}
		payload := map[string]interface{}{
			"task_id":           taskID,
			promptArg:           prompt,
			"sender_task_id":    s.taskID,
			"sender_session_id": s.sessionID,
		}
		copyOptionalStringArg(payload, req, agentProfileIDArg)
		copyOptionalStringArg(payload, req, "name")
		var result map[string]interface{}
		if err := s.backend.RequestPayload(ctx, ws.ActionMCPSpawnSession, payload, &result); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		data, _ := json.MarshalIndent(result, "", "  ")
		return mcp.NewToolResultText(string(data)), nil
	}
}

func (s *Server) getTaskConversationHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		taskID, err := req.RequireString("task_id")
		if err != nil {
			return mcp.NewToolResultError("task_id is required"), nil
		}
		payload := buildTaskConversationPayload(req, taskID)

		var result map[string]interface{}
		if err := s.backend.RequestPayload(ctx, ws.ActionMCPGetTaskConversation, payload, &result); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		data, _ := json.MarshalIndent(result, "", "  ")
		return mcp.NewToolResultText(string(data)), nil
	}
}

func (s *Server) listTaskSessionsHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		taskID, err := req.RequireString(mcpKeyTaskID)
		if err != nil {
			return mcp.NewToolResultError("task_id is required"), nil
		}
		// current_session_id comes from the session this MCP server is bound
		// to, never from the caller, so "is_current" cannot be spoofed.
		payload := map[string]interface{}{
			mcpKeyTaskID:                  taskID,
			"current_session_id":          s.sessionID,
			"include_session_incarnation": s.mode == ModeExternal,
		}

		var result map[string]interface{}
		if err := s.backend.RequestPayload(ctx, ws.ActionMCPListTaskSessions, payload, &result); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		data, _ := json.MarshalIndent(result, "", "  ")
		return mcp.NewToolResultText(string(data)), nil
	}
}

func (s *Server) listPendingAgentPermissionsHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		taskID, err := req.RequireString(mcpKeyTaskID)
		if err != nil {
			return mcp.NewToolResultError("task_id is required"), nil
		}
		payload := map[string]interface{}{mcpKeyTaskID: taskID}
		copyOptionalStringArg(payload, req, "session_id")
		var result map[string]interface{}
		if err := s.backend.RequestPayload(ctx, ws.ActionMCPListPendingAgentPermissions, payload, &result); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		data, _ := json.MarshalIndent(result, "", "  ")
		return mcp.NewToolResultText(string(data)), nil
	}
}

func (s *Server) resolveAgentPermissionHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		payload := make(map[string]interface{}, 5)
		for _, field := range []string{mcpKeyTaskID, "session_id", "request_id", "pending_id", "option_id"} {
			value, err := req.RequireString(field)
			if err != nil {
				return mcp.NewToolResultError(field + " is required"), nil
			}
			payload[field] = value
		}
		var result map[string]interface{}
		if err := s.backend.RequestPayload(ctx, ws.ActionMCPResolveAgentPermission, payload, &result); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		data, _ := json.MarshalIndent(result, "", "  ")
		return mcp.NewToolResultText(string(data)), nil
	}
}

func buildTaskConversationPayload(req mcp.CallToolRequest, taskID string) map[string]interface{} {
	payload := map[string]interface{}{"task_id": taskID}
	copyOptionalStringArg(payload, req, "session_id")
	copyOptionalStringArg(payload, req, "before")
	copyOptionalStringArg(payload, req, "after")
	copyOptionalStringArg(payload, req, "sort")
	copyOptionalLimitArg(payload, req)
	copyOptionalMessageTypesArg(payload, req)
	if req.GetBool("include_active_turn", false) {
		payload["include_active_turn"] = true
	}
	return payload
}

func copyOptionalStringArg(payload map[string]interface{}, req mcp.CallToolRequest, key string) {
	if value := req.GetString(key, ""); value != "" {
		payload[key] = value
	}
}

func copyOptionalLimitArg(payload map[string]interface{}, req mcp.CallToolRequest) {
	args := req.GetArguments()
	if raw := args["limit"]; raw != nil {
		if limit, ok := raw.(float64); ok {
			payload["limit"] = int(limit)
		}
	}
}

func copyOptionalMessageTypesArg(payload map[string]interface{}, req mcp.CallToolRequest) {
	args := req.GetArguments()
	raw := args["message_types"]
	if raw == nil {
		return
	}
	items, ok := raw.([]interface{})
	if !ok {
		return
	}
	types := make([]string, 0, len(items))
	for _, item := range items {
		value, ok := item.(string)
		if !ok || value == "" {
			continue
		}
		types = append(types, value)
	}
	if len(types) > 0 {
		payload["message_types"] = types
	}
}

func (s *Server) askUserQuestionHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		questions, errResult := parseQuestions(req)
		if errResult != nil {
			return errResult, nil
		}

		questionCtx := readQuestionContext(req)
		payload := map[string]interface{}{
			"session_id": s.sessionID,
			questionsArg: questions,
			"context":    questionCtx,
		}
		// Carry the connection-scoped transport identity so an exact retry of
		// an interrupted call reconciles to the bundle it already created.
		if retryKey := clarificationRetryKey(ctx, req); retryKey != "" {
			payload[retryKeyArg] = retryKey
		}

		s.settlePostedMessages(ctx)

		// Use the MCP request context from the agent. This ensures that if the agent's
		// MCP client times out, we'll detect it and not update the session state.
		var result map[string]interface{}
		if err := s.backend.RequestPayload(ctx, ws.ActionMCPAskUserQuestion, payload, &result); err != nil {
			if ctx.Err() != nil {
				// Agent's MCP client disconnected/timed out. Notify backend to cancel
				// pending clarifications so the user's answer goes through the event
				// fallback path immediately instead of waiting for the watchdog.
				go s.notifyClarificationTimeout()
			}
			return mcp.NewToolResultError(err.Error()), nil
		}

		return extractQuestionAnswers(result, questions), nil
	}
}

func (s *Server) askParentQuestionHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		raw, errResult := decodeQuestionsArg(req)
		if errResult != nil {
			return errResult, nil
		}
		if parentQuestionsCarryImages(raw) {
			return mcp.NewToolResultError("parent questions do not support images"), nil
		}
		questions, errResult := parseQuestions(req)
		if errResult != nil {
			return errResult, nil
		}
		payload := map[string]interface{}{
			"task_id":    s.taskID,
			"session_id": s.sessionID,
			questionsArg: questions,
			"context":    readQuestionContext(req),
		}
		var result map[string]interface{}
		if err := s.backend.RequestPayload(ctx, ws.ActionMCPAskParentQuestion, payload, &result); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		data, _ := json.MarshalIndent(result, "", "  ")
		return mcp.NewToolResultText(string(data)), nil
	}
}

func readQuestionContext(req mcp.CallToolRequest) string {
	paragraphs := req.GetStringSlice(contextParagraphsArg, nil)
	if len(paragraphs) > 0 {
		return strings.Join(paragraphs, "\n\n")
	}
	return req.GetString("context", "")
}

// emitKeepAlivePings invokes send on every interval tick until stop is closed or
// ctx is cancelled. It is the transport-agnostic core of the tool keepalive, split out so the timing loop is unit-testable without a live MCP
// session.
func emitKeepAlivePings(ctx context.Context, stop <-chan struct{}, interval time.Duration, send func()) {
	if interval <= 0 || send == nil {
		return
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ctx.Done():
			return
		case <-ticker.C:
			select {
			case <-stop:
				return
			default:
			}
			send()
		}
	}
}

// parentQuestionsCarryImages reports image fields on raw parent questions,
// before validation, so parents get one clear rejection for any image field.
func parentQuestionsCarryImages(questions []map[string]interface{}) bool {
	for _, q := range questions {
		if _, ok := q["images"]; ok {
			return true
		}
		if _, ok := q["image_groups"]; ok {
			return true
		}
		options, _ := q[optionsArg].([]interface{})
		for _, option := range options {
			if fields, ok := option.(map[string]interface{}); ok {
				if _, has := fields["images"]; has {
					return true
				}
			}
		}
	}
	return false
}

// parseQuestions extracts and validates the "questions" array from the request.
// Returns the normalized question payloads (with auto-assigned ids) on success
// or a tool-result error describing the first validation failure.
func parseQuestions(req mcp.CallToolRequest) ([]map[string]interface{}, *mcp.CallToolResult) {
	questions, errResult := decodeQuestionsArg(req)
	if errResult != nil {
		return nil, errResult
	}

	seenIDs := map[string]bool{}
	for i, q := range questions {
		if errResult := normalizeAndValidateQuestion(q, i, seenIDs); errResult != nil {
			return nil, errResult
		}
		questions[i] = q
	}
	if err := validateQuestionImagePayloads(questions); err != nil {
		return nil, mcp.NewToolResultError(err.Error())
	}
	return questions, nil
}

// decodeQuestionsArg unmarshals the raw "questions" argument and enforces
// the bundle-size invariants (1..4 questions).
func decodeQuestionsArg(req mcp.CallToolRequest) ([]map[string]interface{}, *mcp.CallToolResult) {
	args := req.GetArguments()
	questionsRaw, ok := args[questionsArg]
	if !ok {
		return nil, mcp.NewToolResultError("questions is required (array of 1-4 question objects)")
	}
	questionsJSON, err := json.Marshal(questionsRaw)
	if err != nil {
		return nil, mcp.NewToolResultError(fmt.Sprintf("failed to parse questions: %v", err))
	}
	var questions []map[string]interface{}
	if err := json.Unmarshal(questionsJSON, &questions); err != nil {
		return nil, mcp.NewToolResultError(`questions must be an array of objects with "prompt" and "options". Example: [{"prompt": "...", "options": [{"label": "A", "description": "..."}, {"label": "B", "description": "..."}]}]`)
	}
	if len(questions) < 1 {
		return nil, mcp.NewToolResultError("questions must contain at least 1 question")
	}
	if len(questions) > 4 {
		return nil, mcp.NewToolResultError("questions must contain at most 4 questions")
	}
	return questions, nil
}

// normalizeAndValidateQuestion mutates a question payload in place: assigns a
// default id, parses options, and reports the first validation failure.
func normalizeAndValidateQuestion(q map[string]interface{}, index int, seenIDs map[string]bool) *mcp.CallToolResult {
	prompt, hasPrompt := q[promptArg].(string)
	if !hasPrompt || prompt == "" {
		return mcp.NewToolResultError(fmt.Sprintf("question %d is missing required 'prompt' field", index+1))
	}
	id, _ := q[idArg].(string)
	if id == "" {
		id = fmt.Sprintf("q%d", index+1)
		q[idArg] = id
	}
	if seenIDs[id] {
		return mcp.NewToolResultError(fmt.Sprintf("question %d has duplicate id %q", index+1, id))
	}
	seenIDs[id] = true
	if value, exists := q[allowCustomTextArg]; exists {
		if _, ok := value.(bool); !ok {
			return mcp.NewToolResultError(fmt.Sprintf("question %d field %q must be a boolean", index+1, allowCustomTextArg))
		}
	}

	options, errResult := decodeOptionsForQuestion(q, index)
	if errResult != nil {
		return errResult
	}
	if errResult := validateAndNormalizeOptions(options, index+1); errResult != nil {
		return errResult
	}
	q[optionsArg] = options
	return nil
}

func decodeOptionsForQuestion(q map[string]interface{}, index int) ([]map[string]interface{}, *mcp.CallToolResult) {
	optionsRaw, hasOptions := q[optionsArg]
	if !hasOptions {
		return nil, mcp.NewToolResultError(fmt.Sprintf("question %d is missing required 'options' field", index+1))
	}
	optionsJSON, err := json.Marshal(optionsRaw)
	if err != nil {
		return nil, mcp.NewToolResultError(fmt.Sprintf("question %d: failed to parse options: %v", index+1, err))
	}
	var options []map[string]interface{}
	if err := json.Unmarshal(optionsJSON, &options); err != nil {
		return nil, mcp.NewToolResultError(fmt.Sprintf("question %d: options must be an array of objects with 'label' and 'description' fields", index+1))
	}
	if len(options) < 2 {
		return nil, mcp.NewToolResultError(fmt.Sprintf("question %d must have at least 2 options", index+1))
	}
	if len(options) > 6 {
		return nil, mcp.NewToolResultError(fmt.Sprintf("question %d must have at most 6 options", index+1))
	}
	return options, nil
}

// validateAndNormalizeOptions checks each option for required fields and assigns a default option_id.
func validateAndNormalizeOptions(options []map[string]interface{}, questionNum int) *mcp.CallToolResult {
	for i, opt := range options {
		label, hasLabel := opt[labelArg].(string)
		if !hasLabel || label == "" {
			return mcp.NewToolResultError(fmt.Sprintf("question %d option %d is missing required 'label' field (1-5 words describing the choice)", questionNum, i+1))
		}
		description, hasDesc := opt[descriptionArg].(string)
		if !hasDesc || description == "" {
			return mcp.NewToolResultError(fmt.Sprintf("question %d option %d is missing required 'description' field (explanation of what this option means)", questionNum, i+1))
		}
		// Generate option_id if not provided
		if _, hasID := opt[optionIDFieldName].(string); !hasID {
			opt[optionIDFieldName] = fmt.Sprintf("q%d_opt%d", questionNum, i+1)
		}
	}
	return nil
}

// extractQuestionAnswers converts the backend response into a JSON tool result
// keyed by question id. The shape is consistent across happy / rejected paths
// so the agent can always parse the response as a JSON object — rejected
// bundles emit an envelope { "rejected": true, "reject_reason": "..." } as
// well as per-question stub entries.
func extractQuestionAnswers(result map[string]interface{}, questions []map[string]interface{}) *mcp.CallToolResult {
	rejected, _ := result["rejected"].(bool)
	rejectReason, _ := result["reject_reason"].(string)

	out := make(map[string]interface{}, len(questions)+2)
	if rejected {
		out[rejectedFieldKey] = true
		if rejectReason != "" {
			out["reject_reason"] = rejectReason
		}
	}

	answers, _ := result["answers"].([]interface{})
	answersByID := make(map[string]map[string]interface{}, len(answers))
	for _, raw := range answers {
		ans, ok := raw.(map[string]interface{})
		if !ok {
			continue
		}
		qid, _ := ans[questionIDFieldKey].(string)
		if qid == "" {
			continue
		}
		answersByID[qid] = simplifyAnswer(ans, rejected)
	}

	for _, q := range questions {
		qid, _ := q[idArg].(string)
		if qid == "" {
			continue
		}
		if entry, ok := answersByID[qid]; ok {
			if label := selectedAnswerLabel(q, entry); label != "" {
				entry["selected_label"] = label
			}
			out[qid] = entry
			continue
		}
		stub := map[string]interface{}{answeredFieldKey: false}
		if rejected {
			stub[rejectedFieldKey] = true
		}
		out[qid] = stub
	}

	if len(out) == 0 {
		// Nothing matched by id — surface the raw payload so the agent can still inspect it.
		data, _ := json.MarshalIndent(result, "", "  ")
		return mcp.NewToolResultStructured(result, string(data))
	}

	data, _ := json.MarshalIndent(out, "", "  ")
	return mcp.NewToolResultStructured(out, string(data))
}

// selectedAnswerLabel returns the offered label only when the selected ID
// identifies exactly one option. Missing or ambiguous selections return no label.
func selectedAnswerLabel(question, answer map[string]interface{}) string {
	selected, _ := answer["selected_option"].(string)
	if selected == "" {
		return ""
	}
	options, _ := question[optionsArg].([]map[string]interface{})
	var label string
	matches := 0
	for _, option := range options {
		if option[optionIDFieldName] == selected {
			matches++
			label, _ = option[labelArg].(string)
		}
	}
	if matches != 1 {
		return ""
	}
	return label
}

// simplifyAnswer normalizes the answer map. Single-choice per question, but
// the user can also type a custom text alongside an option pick — we preserve
// both fields so the agent gets the full context. When the bundle was
// rejected we annotate the entry to make the partial-answer scenario explicit.
//
// Output shape (one or more keys may be set):
//
//	{"selected_option": "<id>"}
//	{"custom_text": "<text>"}
//	{"selected_option": "<id>", "custom_text": "<text>"}
//	{"answered": false}
func simplifyAnswer(ans map[string]interface{}, rejected bool) map[string]interface{} {
	out := map[string]interface{}{}
	if selected, ok := ans["selected_options"].([]interface{}); ok && len(selected) > 0 {
		if first, ok := selected[0].(string); ok && first != "" {
			out["selected_option"] = first
		}
	}
	if customText, ok := ans["custom_text"].(string); ok && customText != "" {
		out["custom_text"] = customText
	}
	if attachments, ok := ans["attachments"].([]interface{}); ok && len(attachments) > 0 {
		out["attachments"] = attachments
	}
	if annotations, ok := ans["annotations"].([]interface{}); ok && len(annotations) > 0 {
		out["annotations"] = annotations
	}
	if rejected && len(out) == 0 {
		return map[string]interface{}{answeredFieldKey: false, rejectedFieldKey: true}
	}
	if len(out) == 0 {
		return map[string]interface{}{answeredFieldKey: false}
	}
	return out
}

// notifyClarificationTimeout sends a fire-and-forget notification to the backend
// that the agent's MCP client disconnected while waiting for a clarification response.
// The backend cancels the pending clarification so the user's answer goes through
// the event fallback path (new turn) instead of the primary path (same turn).
func (s *Server) notifyClarificationTimeout() {
	payload := map[string]string{"session_id": s.sessionID}
	if err := s.backend.RequestPayload(WithNoWait(context.Background()), ws.ActionMCPClarificationTimeout, payload, nil); err != nil {
		s.logger.Warn("failed to notify backend of clarification timeout",
			zap.String("session_id", s.sessionID),
			zap.Error(err))
	}
}

// resolveTaskID resolves the task a plan/walkthrough/review tool call targets.
//
// An explicitly provided task_id argument wins; the session-bound task is only a
// fallback for when the argument is absent (or the server is not session-bound,
// e.g. external mode). The tool schemas advertise task_id as a first-class
// parameter, so a caller that names another task — a parent reading its child's
// plan, say — must reach that task, exactly like message_task_kandev /
// stop_task_kandev already address tasks other than the caller's own.
//
// Honoring the explicit value is safe because cross-task access is authorized on
// the backend against the *stream owner's* identity: internal/mcp/scope attaches
// that identity from the agent's own execution (task → workspace → owner), never
// from the request payload, and the plan/walkthrough/review services then gate
// the target task_id through the same workspace-ownership check every other
// cross-task surface uses. A task outside the caller's reach is rejected there,
// not served.
//
// This replaces the earlier behavior, which silently discarded the argument and
// always used the bound task — turning a cross-task read into a wrong-task read
// (and a cross-task write into a wrong-task write) with no error. The pin was a
// blunt guard against LLM-hallucinated task IDs; the backend authorization above
// is the precise one, so the silent misdirection is no longer worth its cost.
func (s *Server) resolveTaskID(req mcp.CallToolRequest) (string, error) {
	if explicit := req.GetString(mcpKeyTaskID, ""); explicit != "" {
		return explicit, nil
	}
	if s.taskID != "" {
		return s.taskID, nil
	}
	return "", fmt.Errorf("task_id is required")
}

// stringField reads a string value from a decoded backend response, returning
// "" for a missing key or a non-string value.
func stringField(result map[string]interface{}, key string) string {
	value, _ := result[key].(string)
	return value
}

// planWriteAck renders the acknowledgement returned by the plan create/update
// tools. The backend echoes the stored plan in full, and handing that back to
// the agent that just sent it duplicated the plan in the agent's context on
// every sync — measurably the largest single contributor to context growth in
// plan-heavy sessions. Confirm the write, its identity and its size instead,
// and leave the content to get_task_plan_kandev.
func planWriteAck(action string, result map[string]interface{}, sentContent string) *mcp.CallToolResult {
	// Prefer the stored length: it confirms what the backend persisted rather
	// than what this call happened to send.
	size := len(sentContent)
	if stored, ok := result["content"].(string); ok {
		size = len(stored)
	}
	ack := fmt.Sprintf("Plan %s successfully: task_id=%s, title=%q, %d bytes",
		action, stringField(result, mcpKeyTaskID), stringField(result, titleArg), size)
	if updatedAt := stringField(result, "updated_at"); updatedAt != "" {
		ack += ", updated_at=" + updatedAt
	}
	if version := stringField(result, "version"); version != "" {
		ack += ", version=" + version
	}
	ack += ". Plan content is omitted from this response; read it back with get_task_plan_kandev if needed."
	if warning := stringField(result, "plan_write_warning"); warning != "" {
		ack += "\n\n" + warning
	}
	return mcp.NewToolResultText(ack)
}

// planToolError preserves the structured correction data attached to a safe
// plan-write rejection when the MCP bridge turns a backend error into text.
func planToolError(err error) string {
	var backendErr *BackendError
	if !errors.As(err, &backendErr) || len(backendErr.Details) == 0 {
		return err.Error()
	}
	parts := make([]string, 0, 5)
	for _, key := range []string{"reason", "next_action", "current_version", "current_revision_version", "write_applied"} {
		if value, ok := backendErr.Details[key]; ok {
			parts = append(parts, fmt.Sprintf("%s=%v", key, value))
		}
	}
	if len(parts) == 0 {
		return err.Error()
	}
	return err.Error() + " " + strings.Join(parts, "; ")
}

func (s *Server) createTaskPlanHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		taskID, err := s.resolveTaskID(req)
		if err != nil {
			return mcp.NewToolResultError("task_id is required"), nil
		}
		// Checked before RequireString ("content"), so a non-empty mode argument is
		// rejected even when content is also present but empty. content is
		// schema-required, so a
		// call missing content entirely never reaches this handler at all -
		// the server's generic MCP argument-schema validator rejects it
		// first; that generic message is acceptable here because create has
		// no ordering requirement between mode and content the way
		// update. This tool has no
		// mode of its own — wrongType is folded into the reject rather than
		// silently treated as absent, since a non-empty-but-wrongly-typed
		// mode is not "absent or empty" either; in practice the schema's own
		// type constraint on "mode" already rejects a non-string value
		// before this runs, so wrongType here is defense-in-depth against a
		// future schema change, not the primary guard.
		if mode, present, wrongType := planModeArg(req); present && (wrongType || mode != "") {
			return mcp.NewToolResultError(fmt.Sprintf(
				"mode is not supported by create_task_plan_kandev; use update_task_plan_kandev with mode=%q to add a section to an existing plan without resending it",
				taskcontract.PlanWriteModeAppend,
			)), nil
		}
		content, err := req.RequireString("content")
		if err != nil {
			return mcp.NewToolResultError("content is required"), nil
		}
		title := req.GetString("title", "Plan")

		payload := map[string]interface{}{
			"task_id":    taskID,
			"content":    content,
			"title":      title,
			"created_by": "agent",
		}
		if expectedVersion := req.GetString("expected_version", ""); expectedVersion != "" {
			payload["expected_version"] = expectedVersion
		}
		if req.GetBool("allow_truncation", false) {
			payload["allow_truncation"] = true
		}
		var result map[string]interface{}
		if err := s.backend.RequestPayload(ctx, ws.ActionMCPCreateTaskPlan, payload, &result); err != nil {
			return mcp.NewToolResultError(planToolError(err)), nil
		}
		return planWriteAck("created", result, content), nil
	}
}

func (s *Server) getTaskPlanHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		taskID, err := s.resolveTaskID(req)
		if err != nil {
			return mcp.NewToolResultError("task_id is required"), nil
		}

		arguments, marshalErr := json.Marshal(req.GetArguments())
		if marshalErr != nil {
			return mcp.NewToolResultError("invalid plan read arguments"), nil
		}
		options, parseErr := taskcontract.ParsePlanReadOptions(arguments)
		if parseErr != nil {
			return mcp.NewToolResultError(parseErr.Error()), nil
		}
		payload := planReadRequestPayload(taskID, options)
		var result map[string]interface{}
		if err := s.backend.RequestPayload(ctx, ws.ActionMCPGetTaskPlan, payload, &result); err != nil {
			return mcp.NewToolResultError(planToolError(err)), nil
		}

		// Check if plan exists
		if len(result) == 0 {
			return mcp.NewToolResultText("No plan exists for this task yet."), nil
		}

		// Keep metadata separate from the content block. This lets an agent read
		// the exact stored document while still receiving the version needed for
		// its next conditional write.
		if content, ok := result["content"].(string); ok {
			metadata := make(map[string]interface{}, len(result))
			for key, value := range result {
				if key != "content" {
					metadata[key] = value
				}
			}
			metadata["content_bytes"] = len(content)
			data, marshalErr := json.MarshalIndent(metadata, "", "  ")
			if marshalErr != nil {
				return mcp.NewToolResultError("failed to format plan metadata"), nil
			}
			return &mcp.CallToolResult{Content: []mcp.Content{
				mcp.NewTextContent("Plan metadata:\n" + string(data)),
				mcp.NewTextContent(content),
			}}, nil
		}

		data, _ := json.MarshalIndent(result, "", "  ")
		return mcp.NewToolResultText(string(data)), nil
	}
}

func planReadRequestPayload(taskID string, options taskcontract.PlanReadOptions) map[string]interface{} {
	payload := map[string]interface{}{"task_id": taskID}
	if options.Offset != nil {
		payload["offset"] = *options.Offset
	}
	if options.Limit != nil {
		payload["limit"] = *options.Limit
	}
	if options.ExpectedVersion != nil {
		payload["expected_version"] = *options.ExpectedVersion
	}
	return payload
}

func (s *Server) updateTaskPlanHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		taskID, err := s.resolveTaskID(req)
		if err != nil {
			return mcp.NewToolResultError("task_id is required"), nil
		}

		// Mode is checked before content, mirroring
		// precedence: mode validity is decided
		// entirely from the request itself, so it is resolved before a
		// round trip. GetString would silently read a non-string mode as
		// absent and default to the destructive replace behavior
		// so the type is checked explicitly -
		// though in practice the schema's own type constraint on "mode"
		// already rejects a non-string value before this handler runs, so
		// this is defense-in-depth against a future schema change, not the
		// primary guard. content is deliberately NOT schema-required (see
		// its registration in registerPlanTools) and read permissively
		// here rather than with RequireString: "content is required" is
		// PlanService.UpdatePlan's call to make, after authorization, so
		// that a denied caller never learns content validity for a task it
		// cannot reach.
		mode, _, wrongType := planModeArg(req)
		if wrongType {
			return mcp.NewToolResultError(fmt.Sprintf("mode must be a string; accepted values are %q and %q", taskcontract.PlanWriteModeReplace, taskcontract.PlanWriteModeAppend)), nil
		}
		if mode != "" {
			if _, err := taskcontract.ParsePlanWriteMode(mode); err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
		}

		content := req.GetString("content", "")
		title := req.GetString("title", "")

		payload := map[string]interface{}{
			"task_id":    taskID,
			"content":    content,
			"created_by": "agent",
		}
		if title != "" {
			payload["title"] = title
		}
		if mode != "" {
			payload["mode"] = mode
		}
		if expectedVersion := req.GetString("expected_version", ""); expectedVersion != "" {
			payload["expected_version"] = expectedVersion
		}
		if req.GetBool("allow_truncation", false) {
			payload["allow_truncation"] = true
		}

		var result map[string]interface{}
		if err := s.backend.RequestPayload(ctx, ws.ActionMCPUpdateTaskPlan, payload, &result); err != nil {
			return mcp.NewToolResultError(planToolError(err)), nil
		}
		return planWriteAck("updated", result, content), nil
	}
}

func (s *Server) editTaskPlanHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		taskID, err := s.resolveTaskID(req)
		if err != nil {
			return mcp.NewToolResultError("task_id is required"), nil
		}
		oldText, err := req.RequireString("old_text")
		if err != nil {
			return mcp.NewToolResultError("old_text is required"), nil
		}
		newText, err := req.RequireString("new_text")
		if err != nil {
			return mcp.NewToolResultError("new_text is required; use an empty string to delete the match"), nil
		}
		expectedVersion, err := req.RequireString("expected_version")
		if err != nil {
			return mcp.NewToolResultError("expected_version is required"), nil
		}

		payload := map[string]interface{}{
			"task_id":          taskID,
			"old_text":         oldText,
			"new_text":         newText,
			"expected_version": expectedVersion,
			"created_by":       "agent",
		}
		if req.GetBool("allow_truncation", false) {
			payload["allow_truncation"] = true
		}
		var result map[string]interface{}
		if err := s.backend.RequestPayload(ctx, ws.ActionMCPEditTaskPlan, payload, &result); err != nil {
			return mcp.NewToolResultError(planToolError(err)), nil
		}
		return planWriteAck("edited", result, newText), nil
	}
}

// planModeArg reads the optional "mode" tool argument. It distinguishes a
// value present but not a string from one genuinely absent: silently
// treating the former as absent (as GetString would) defaults a malformed
// request to destructive replace behavior. value is "" whenever wrongType is
// true.
func planModeArg(req mcp.CallToolRequest) (value string, present, wrongType bool) {
	raw, ok := req.GetArguments()["mode"]
	if !ok {
		return "", false, false
	}
	s, ok := raw.(string)
	if !ok {
		return "", true, true
	}
	return s, true, false
}

func (s *Server) deleteTaskPlanHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		taskID, err := s.resolveTaskID(req)
		if err != nil {
			return mcp.NewToolResultError("task_id is required"), nil
		}

		payload := map[string]string{"task_id": taskID}
		var result map[string]interface{}
		if err := s.backend.RequestPayload(ctx, ws.ActionMCPDeleteTaskPlan, payload, &result); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return mcp.NewToolResultText("Plan deleted successfully."), nil
	}
}

func (s *Server) showWalkthroughHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		taskID, err := s.resolveTaskID(req)
		if err != nil {
			return mcp.NewToolResultError("task_id is required"), nil
		}
		args := req.GetArguments()
		stepsRaw, ok := args["steps"]
		if !ok {
			return mcp.NewToolResultError("steps is required (array of {file, line, text} objects)"), nil
		}

		payload := map[string]interface{}{
			"task_id": taskID,
			"title":   req.GetString("title", "Walkthrough"),
			"steps":   stepsRaw,
		}
		var result map[string]interface{}
		if err := s.backend.RequestPayload(ctx, ws.ActionMCPShowWalkthrough, payload, &result); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		data, _ := json.MarshalIndent(result, "", "  ")
		return mcp.NewToolResultText(fmt.Sprintf("Walkthrough saved:\n%s", string(data))), nil
	}
}

func (s *Server) publishReviewFindingsHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		taskID, err := s.resolveTaskID(req)
		if err != nil {
			return mcp.NewToolResultError("task_id is required"), nil
		}
		findingsRaw, ok := req.GetArguments()["findings"]
		if !ok {
			return mcp.NewToolResultError(
				"findings is required (array of {file, line, severity, category, title, body} objects)"), nil
		}

		payload := map[string]interface{}{
			"task_id":  taskID,
			"summary":  req.GetString("summary", ""),
			"findings": findingsRaw,
		}
		var result map[string]interface{}
		if err := s.backend.RequestPayload(ctx, ws.ActionMCPPublishReviewFindings, payload, &result); err != nil {
			// A validation failure rejects the whole batch, so the agent can fix
			// the offending entry and call again.
			return mcp.NewToolResultError(err.Error()), nil
		}
		data, _ := json.MarshalIndent(result, "", "  ")
		return mcp.NewToolResultText(fmt.Sprintf("Review findings published:\n%s", string(data))), nil
	}
}

func (s *Server) getWalkthroughHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		taskID, err := s.resolveTaskID(req)
		if err != nil {
			return mcp.NewToolResultError("task_id is required"), nil
		}
		payload := map[string]string{"task_id": taskID}
		var result map[string]interface{}
		if err := s.backend.RequestPayload(ctx, ws.ActionMCPGetWalkthrough, payload, &result); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		if len(result) == 0 {
			return mcp.NewToolResultText("No walkthrough exists for this task yet."), nil
		}
		data, _ := json.MarshalIndent(result, "", "  ")
		return mcp.NewToolResultText(string(data)), nil
	}
}

func (s *Server) deleteWalkthroughHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		taskID, err := s.resolveTaskID(req)
		if err != nil {
			return mcp.NewToolResultError("task_id is required"), nil
		}
		payload := map[string]string{"task_id": taskID}
		var result map[string]interface{}
		if err := s.backend.RequestPayload(ctx, ws.ActionMCPDeleteWalkthrough, payload, &result); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return mcp.NewToolResultText("Walkthrough deleted successfully."), nil
	}
}
