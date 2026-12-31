// Package types provides shared types for agentctl packages.
// This breaks import cycles between adapter and acp packages.
//
// For stream protocol message types, see the streams subpackage.
package types

import (
	"context"
	mcpprofile "github.com/kandev/kandev/internal/mcp/profile"
	"time"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

// Re-export stream types for convenience.
// New code may import from the streams package directly.
type (
	// Agent event stream types
	AgentEvent = streams.AgentEvent
	PlanEntry  = streams.PlanEntry

	// Permission stream types
	PermissionNotification    = streams.PermissionNotification
	PermissionOption          = streams.PermissionOption
	PermissionActionType      = streams.PermissionActionType
	PermissionOptionKind      = streams.PermissionOptionKind
	PermissionRespondRequest  = streams.PermissionRespondRequest
	PermissionRespondResponse = streams.PermissionRespondResponse

	// Git stream types
	GitStatusUpdate             = streams.GitStatusUpdate
	GitCommitNotification       = streams.GitCommitNotification
	GitResetNotification        = streams.GitResetNotification
	GitBranchSwitchNotification = streams.GitBranchSwitchNotification
	FileChangeFacet             = streams.FileChangeFacet
	FileInfo                    = streams.FileInfo

	// File stream types
	FileChangeNotification         = streams.FileChangeNotification
	FileListUpdate                 = streams.FileListUpdate
	FileEntry                      = streams.FileEntry
	FileTreeNode                   = streams.FileTreeNode
	FileTreeRequest                = streams.FileTreeRequest
	FileTreeResponse               = streams.FileTreeResponse
	IgnoredEntry                   = streams.IgnoredEntry
	WorkspaceIgnoredFiles          = streams.WorkspaceIgnoredFiles
	FileContentRequest             = streams.FileContentRequest
	FileContentResponse            = streams.FileContentResponse
	FileSearchRequest              = streams.FileSearchRequest
	FileSearchResult               = streams.FileSearchResult
	FileSearchResponse             = streams.FileSearchResponse
	WorkspaceContentSearchRequest  = streams.WorkspaceContentSearchRequest
	WorkspaceContentMatchRange     = streams.WorkspaceContentMatchRange
	WorkspaceContentSearchResult   = streams.WorkspaceContentSearchResult
	WorkspaceContentSearchResponse = streams.WorkspaceContentSearchResponse

	// Shell stream types
	ShellMessage        = streams.ShellMessage
	ShellStatusResponse = streams.ShellStatusResponse
	ShellBufferResponse = streams.ShellBufferResponse

	// Process stream types
	ProcessKind         = streams.ProcessKind
	ProcessStatus       = streams.ProcessStatus
	ProcessOutput       = streams.ProcessOutput
	ProcessStatusUpdate = streams.ProcessStatusUpdate
)

// Re-export stream constants for convenience.
const (
	AgentConfigureErrorCodeAgentRunning = "agent_running"

	// Agent event types (preferred)
	EventTypeMessageChunk = streams.EventTypeMessageChunk
	EventTypeReasoning    = streams.EventTypeReasoning
	EventTypeToolCall     = streams.EventTypeToolCall
	EventTypeToolUpdate   = streams.EventTypeToolUpdate
	EventTypePlan         = streams.EventTypePlan
	EventTypeComplete     = streams.EventTypeComplete
	EventTypeError        = streams.EventTypeError

	// Permission action types
	ActionTypeCommand   = streams.ActionTypeCommand
	ActionTypeFileWrite = streams.ActionTypeFileWrite
	ActionTypeFileRead  = streams.ActionTypeFileRead
	ActionTypeNetwork   = streams.ActionTypeNetwork
	ActionTypeMCPTool   = streams.ActionTypeMCPTool
	ActionTypeOther     = streams.ActionTypeOther

	// File operation types
	FileOpCreate  = streams.FileOpCreate
	FileOpWrite   = streams.FileOpWrite
	FileOpRemove  = streams.FileOpRemove
	FileOpRename  = streams.FileOpRename
	FileOpChmod   = streams.FileOpChmod
	FileOpRefresh = streams.FileOpRefresh

	WorkspaceContentSearchMaxQueryRunes = streams.WorkspaceContentSearchMaxQueryRunes

	// Shell message types
	ShellMsgTypeInput  = streams.ShellMsgTypeInput
	ShellMsgTypeOutput = streams.ShellMsgTypeOutput
	ShellMsgTypePing   = streams.ShellMsgTypePing
	ShellMsgTypePong   = streams.ShellMsgTypePong
	ShellMsgTypeExit   = streams.ShellMsgTypeExit

	// Process statuses
	ProcessStatusStarting          = streams.ProcessStatusStarting
	ProcessStatusRunning           = streams.ProcessStatusRunning
	ProcessStatusExited            = streams.ProcessStatusExited
	ProcessStatusReasonOutOfMemory = streams.ProcessStatusReasonOutOfMemory
	ProcessStatusFailed            = streams.ProcessStatusFailed
	ProcessStatusStopped           = streams.ProcessStatusStopped

	// Process kinds
	ProcessKindAgentPassthrough = streams.ProcessKindAgentPassthrough
	ProcessKindCustom           = streams.ProcessKindCustom
	ProcessKindCleanup          = streams.ProcessKindCleanup
	ProcessKindDev              = streams.ProcessKindDev
)

// PermissionRequest represents a permission request from the agent.
// This is used internally by adapters and is not sent over streams directly.
type PermissionRequest struct {
	SessionID        string             `json:"session_id"`
	ToolCallID       string             `json:"tool_call_id"`
	ParentToolCallID string             `json:"-"`
	Title            string             `json:"title"`
	Options          []PermissionOption `json:"options"`

	// ToolName is the optional programmatic identity supplied by ACP. It is
	// retained for internal permission policy decisions and is never serialized
	// into public permission snapshots.
	ToolName *string `json:"-"`
	// ToolMeta contains provider-specific ACP metadata used by adapter dialects.
	// It is internal and must not be exposed through permission snapshots.
	ToolMeta map[string]any `json:"-"`

	// PendingID is the unique identifier for this permission request.
	// If set by the adapter (e.g., OpenCode's "per_xxx" ID or Claude Code's requestID),
	// the process manager will use this ID instead of generating a new one.
	// This ensures the frontend and backend use the same ID for permission response lookups.
	// If empty, the process manager will generate a unique ID.
	PendingID string `json:"pending_id,omitempty"`

	// HumanInput marks a provider-native question that only a person can
	// answer. The host classifies it before any automatic permission policy
	// runs; it is never inferred from question prose or option count.
	HumanInput bool `json:"human_input,omitempty"`

	// Background marks a request from a subagent that works independently of
	// the foreground turn.
	Background bool `json:"-"`

	// ActionType categorizes the action requiring approval.
	// Use ActionType* constants: "command", "file_write", "network", "mcp_tool", etc.
	ActionType string `json:"action_type,omitempty"`

	// ActionDetails contains structured details about the action.
	// For commands: {"command": ["ls", "-la"], "cwd": "/path"}
	// For files: {"path": "/file.go", "diff": "..."}
	// For MCP tools: {"server": "...", "tool": "...", "arguments": {...}}
	ActionDetails map[string]interface{} `json:"action_details,omitempty"`
}

// PermissionResponse is the user's response to a permission request.
// This is used internally by adapters.
type PermissionResponse struct {
	OptionID  string `json:"option_id,omitempty"`
	Cancelled bool   `json:"cancelled,omitempty"`

	// ResponseMetadata contains protocol-specific response data.
	// For Codex: {"accept_settings": {"for_session": true}}
	ResponseMetadata map[string]interface{} `json:"response_metadata,omitempty"`
}

// PermissionHandler is called when the agent requests permission for an action.
type PermissionHandler func(ctx context.Context, req *PermissionRequest) (*PermissionResponse, error)

// WorkspaceMessageType represents the type of workspace stream message
type WorkspaceMessageType string

// McpServer represents an MCP server configuration.
// Supports both stdio (command+args) and SSE (url) transports.
type McpServer struct {
	Name    string            `json:"name"`
	Command string            `json:"command,omitempty"` // For stdio transport
	Args    []string          `json:"args,omitempty"`    // For stdio transport
	URL     string            `json:"url,omitempty"`     // For SSE/HTTP transport
	Type    string            `json:"type,omitempty"`    // "stdio", "sse", "http", or "streamable_http"
	Env     map[string]string `json:"env,omitempty"`     // Environment variables (stdio transport)
	Headers map[string]string `json:"headers,omitempty"` // HTTP headers (SSE/HTTP transport)
	// The following fields are backend-only evidence metadata. They are
	// intentionally omitted from protocol JSON sent to agentctl and providers.
	BuiltinPackage     mcpprofile.PackageID `json:"-"`
	DefinitionID       string               `json:"-"`
	DefinitionRevision int64                `json:"-"`
	Origins            []McpServerOrigin    `json:"-"`
}

// McpServerOrigin is backend-owned scope metadata carried alongside an MCP
// server until attachment evidence is created. It never enters protocol JSON.
type McpServerOrigin struct {
	Scope       string
	WorkspaceID string
	OwnerID     string
}

const (
	// Workspace stream message types
	WorkspaceMessageTypeShellOutput   WorkspaceMessageType = "shell_output"
	WorkspaceMessageTypeShellInput    WorkspaceMessageType = "shell_input"
	WorkspaceMessageTypeShellExit     WorkspaceMessageType = "shell_exit"
	WorkspaceMessageTypePing          WorkspaceMessageType = "ping"
	WorkspaceMessageTypePong          WorkspaceMessageType = "pong"
	WorkspaceMessageTypeGitStatus     WorkspaceMessageType = "git_status"
	WorkspaceMessageTypeFileChange    WorkspaceMessageType = "file_change"
	WorkspaceMessageTypeError         WorkspaceMessageType = "error"
	WorkspaceMessageTypeConnected     WorkspaceMessageType = "connected"
	WorkspaceMessageTypeShellResize   WorkspaceMessageType = "shell_resize"
	WorkspaceMessageTypeProcessOutput WorkspaceMessageType = "process_output"
	WorkspaceMessageTypeProcessStatus WorkspaceMessageType = "process_status"
	WorkspaceMessageTypeGitCommit     WorkspaceMessageType = "git_commit"
	WorkspaceMessageTypeGitReset      WorkspaceMessageType = "git_reset"
	WorkspaceMessageTypeBranchSwitch  WorkspaceMessageType = "branch_switch"
	// WorkspaceMessageTypeWorktreeInventory reports the linked worktrees of
	// one tracked repository after filtering by task-workspace containment.
	WorkspaceMessageTypeWorktreeInventory WorkspaceMessageType = "worktree_inventory"
)

// WorktreeInventoryEntry describes one linked worktree on a named branch.
type WorktreeInventoryEntry struct {
	Path    string `json:"path"`
	Branch  string `json:"branch"`
	HeadSHA string `json:"head_sha"`
}

// WorktreeInventory carries the full filtered linked-worktree list for one
// repository. Consumers diff snapshots rather than relying on deltas.
type WorktreeInventory struct {
	RepositoryName string                   `json:"repository_name"`
	CommonDir      string                   `json:"common_dir"`
	Entries        []WorktreeInventoryEntry `json:"entries"`
	ObservedAt     time.Time                `json:"observed_at"`
}

// WorkspaceRootFile describes a regular file outside the repository checkouts
// in a multi-repository task workspace.
type WorkspaceRootFile struct {
	Path       string    `json:"path"`
	Size       int64     `json:"size"`
	ModifiedAt time.Time `json:"modified_at"`
}

// WorkspaceRootDestination identifies a repository checkout that can receive
// a workspace root file.
type WorkspaceRootDestination struct {
	RepositoryName string `json:"repository_name"`
	Path           string `json:"path"`
}

// WorkspaceRootFiles is the bounded listing of files outside repository
// checkouts for a task workspace.
type WorkspaceRootFiles struct {
	Supported    bool                       `json:"supported"`
	Files        []WorkspaceRootFile        `json:"files"`
	Truncated    bool                       `json:"truncated"`
	Destinations []WorkspaceRootDestination `json:"destinations"`
}

// WorkspaceStreamMessage is the unified message format for the workspace stream.
// It carries all workspace events (shell I/O, git status, file changes) with
// message type differentiation.
type WorkspaceStreamMessage struct {
	Type      WorkspaceMessageType `json:"type"`
	Timestamp int64                `json:"timestamp"` // Unix milliseconds

	// Shell fields (for shell_output, shell_input, shell_exit)
	Data string `json:"data,omitempty"` // Shell output or input data
	Code int    `json:"code,omitempty"` // Exit code for shell_exit

	// Shell resize fields (for shell_resize)
	Cols int `json:"cols,omitempty"`
	Rows int `json:"rows,omitempty"`

	// Git status fields (for git_status)
	GitStatus *GitStatusUpdate `json:"git_status,omitempty"`

	// File change fields (for file_change)
	FileChange *FileChangeNotification `json:"file_change,omitempty"`

	// Process fields (for process_output, process_status)
	ProcessOutput *ProcessOutput       `json:"process_output,omitempty"`
	ProcessStatus *ProcessStatusUpdate `json:"process_status,omitempty"`

	// Git commit fields (for git_commit)
	GitCommit *GitCommitNotification `json:"git_commit,omitempty"`

	// Git reset fields (for git_reset)
	GitReset *GitResetNotification `json:"git_reset,omitempty"`

	// Branch switch fields (for branch_switch)
	BranchSwitch *GitBranchSwitchNotification `json:"branch_switch,omitempty"`

	// Worktree inventory fields (for worktree_inventory)
	WorktreeInventory *WorktreeInventory `json:"worktree_inventory,omitempty"`

	// Error fields (for error)
	Error string `json:"error,omitempty"`
}

// NewWorkspaceShellOutput creates a shell output message
func NewWorkspaceShellOutput(data string) WorkspaceStreamMessage {
	return WorkspaceStreamMessage{
		Type:      WorkspaceMessageTypeShellOutput,
		Timestamp: timeNowUnixMilli(),
		Data:      data,
	}
}

// NewWorkspaceShellInput creates a shell input message
func NewWorkspaceShellInput(data string) WorkspaceStreamMessage {
	return WorkspaceStreamMessage{
		Type:      WorkspaceMessageTypeShellInput,
		Timestamp: timeNowUnixMilli(),
		Data:      data,
	}
}

// NewWorkspaceGitStatus creates a git status message
func NewWorkspaceGitStatus(status *GitStatusUpdate) WorkspaceStreamMessage {
	return WorkspaceStreamMessage{
		Type:      WorkspaceMessageTypeGitStatus,
		Timestamp: timeNowUnixMilli(),
		GitStatus: status,
	}
}

// NewWorkspaceGitCommit creates a git commit notification message
func NewWorkspaceGitCommit(commit *GitCommitNotification) WorkspaceStreamMessage {
	return WorkspaceStreamMessage{
		Type:      WorkspaceMessageTypeGitCommit,
		Timestamp: timeNowUnixMilli(),
		GitCommit: commit,
	}
}

// NewWorkspaceGitReset creates a git reset notification message
func NewWorkspaceGitReset(reset *GitResetNotification) WorkspaceStreamMessage {
	return WorkspaceStreamMessage{
		Type:      WorkspaceMessageTypeGitReset,
		Timestamp: timeNowUnixMilli(),
		GitReset:  reset,
	}
}

// NewWorkspaceBranchSwitch creates a branch switch notification message
func NewWorkspaceBranchSwitch(branchSwitch *GitBranchSwitchNotification) WorkspaceStreamMessage {
	return WorkspaceStreamMessage{
		Type:         WorkspaceMessageTypeBranchSwitch,
		Timestamp:    timeNowUnixMilli(),
		BranchSwitch: branchSwitch,
	}
}

// NewWorkspaceWorktreeInventory creates a worktree inventory message.
func NewWorkspaceWorktreeInventory(inventory *WorktreeInventory) WorkspaceStreamMessage {
	return WorkspaceStreamMessage{
		Type:              WorkspaceMessageTypeWorktreeInventory,
		Timestamp:         timeNowUnixMilli(),
		WorktreeInventory: inventory,
	}
}

// NewWorkspaceFileChange creates a file change message
func NewWorkspaceFileChange(notification *FileChangeNotification) WorkspaceStreamMessage {
	return WorkspaceStreamMessage{
		Type:       WorkspaceMessageTypeFileChange,
		Timestamp:  timeNowUnixMilli(),
		FileChange: notification,
	}
}

// NewWorkspaceProcessOutput creates a process output message
func NewWorkspaceProcessOutput(output *ProcessOutput) WorkspaceStreamMessage {
	return WorkspaceStreamMessage{
		Type:          WorkspaceMessageTypeProcessOutput,
		Timestamp:     timeNowUnixMilli(),
		ProcessOutput: output,
	}
}

// NewWorkspaceProcessStatus creates a process status message
func NewWorkspaceProcessStatus(status *ProcessStatusUpdate) WorkspaceStreamMessage {
	return WorkspaceStreamMessage{
		Type:          WorkspaceMessageTypeProcessStatus,
		Timestamp:     timeNowUnixMilli(),
		ProcessStatus: status,
	}
}

// NewWorkspacePong creates a pong message
func NewWorkspacePong() WorkspaceStreamMessage {
	return WorkspaceStreamMessage{
		Type:      WorkspaceMessageTypePong,
		Timestamp: timeNowUnixMilli(),
	}
}

// NewWorkspaceConnected creates a connected message
func NewWorkspaceConnected() WorkspaceStreamMessage {
	return WorkspaceStreamMessage{
		Type:      WorkspaceMessageTypeConnected,
		Timestamp: timeNowUnixMilli(),
	}
}

// NewWorkspacePing creates a ping message
func NewWorkspacePing() WorkspaceStreamMessage {
	return WorkspaceStreamMessage{
		Type:      WorkspaceMessageTypePing,
		Timestamp: timeNowUnixMilli(),
	}
}

// NewWorkspaceShellResize creates a shell resize message
func NewWorkspaceShellResize(cols, rows int) WorkspaceStreamMessage {
	return WorkspaceStreamMessage{
		Type:      WorkspaceMessageTypeShellResize,
		Timestamp: timeNowUnixMilli(),
		Cols:      cols,
		Rows:      rows,
	}
}

// WorkspaceStreamSubscriber is a channel that receives unified workspace messages
type WorkspaceStreamSubscriber chan WorkspaceStreamMessage

// timeNowUnixMilli returns current time in unix milliseconds
func timeNowUnixMilli() int64 {
	return time.Now().UnixMilli()
}

// VscodeStartResponse is returned after starting code-server.
type VscodeStartResponse struct {
	Success bool   `json:"success"`
	Status  string `json:"status,omitempty"`
	Port    int    `json:"port,omitempty"`
	Error   string `json:"error,omitempty"`
}

// VscodeStatusResponse returns the current code-server state.
type VscodeStatusResponse struct {
	Status  string `json:"status"`
	Port    int    `json:"port,omitempty"`
	URL     string `json:"url,omitempty"`
	Error   string `json:"error,omitempty"`
	Message string `json:"message,omitempty"`
}

// VscodeStopResponse is returned after stopping code-server.
type VscodeStopResponse struct {
	Success bool   `json:"success"`
	Error   string `json:"error,omitempty"`
}

// VscodeOpenFileRequest is the request body for opening a file in code-server.
type VscodeOpenFileRequest struct {
	Path string `json:"path"`           // Relative or absolute file path
	Line int    `json:"line,omitempty"` // Line number (1-based, 0 means no line)
	Col  int    `json:"col,omitempty"`  // Column number (1-based, 0 means no column)
}

// VscodeOpenFileResponse is returned after opening a file in code-server.
type VscodeOpenFileResponse struct {
	Success bool   `json:"success"`
	Error   string `json:"error,omitempty"`
}

// IsInjectedBuiltin identifies host-generated package entries. The provenance
// field is never accepted from agent or provider JSON.
func (s McpServer) IsInjectedBuiltin() bool {
	return s.BuiltinPackage != "" && mcpprofile.BuiltinPackageForRuntimeName(s.Name) == s.BuiltinPackage
}
