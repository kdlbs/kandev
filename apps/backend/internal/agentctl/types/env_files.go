package types

import "github.com/kandev/kandev/internal/agentctl/envfile"

// Env file kinds describe where an edit lands.
const (
	// EnvFileKindWorktree is a regular file inside the task workspace.
	EnvFileKindWorktree = "worktree"
	// EnvFileKindShared is an env file in the worktree whose path, through a
	// symlinked file or directory, resolves outside the worktree, such as
	// into the repository's main checkout. Edits change the link target.
	EnvFileKindShared = "shared"
	// EnvFileKindExternal is a symlink that does not resolve to a regular
	// file. It is never read or edited.
	EnvFileKindExternal = "external"
)

// Git ignore states of an env file. Only an untracked worktree file is
// checked; a symlink commit stores only its path, so a linked file's contents
// cannot be committed through the worktree.
const (
	EnvFileIgnored             = "ignored"
	EnvFileNotIgnored          = "not_ignored"
	EnvFileIgnoreNotApplicable = "not_applicable"
	EnvFileIgnoreUnknown       = "unknown"
)

// EnvFile is one discovered dotenv file. Path is repository-relative and uses
// forward slashes.
type EnvFile struct {
	RepositoryName string `json:"repository_name,omitempty"`
	Path           string `json:"path"`
	Kind           string `json:"kind"`
	LinkTarget     string `json:"link_target,omitempty"`
	// TargetID is an opaque identity of the canonical file an edit writes,
	// so an edit can require the same file the listing showed.
	TargetID string `json:"target_id,omitempty"`
	Tracked  bool   `json:"tracked"`
	// IgnoreStatus is one of the EnvFileIgnore* values. An older agentctl
	// omits it, which clients read as EnvFileIgnoreUnknown.
	IgnoreStatus string          `json:"ignore_status,omitempty"`
	TooLarge     bool            `json:"too_large,omitempty"`
	SHA256       string          `json:"sha256,omitempty"`
	Entries      []envfile.Entry `json:"entries"`
}

// EnvFileListing is the discovery result for a task workspace.
type EnvFileListing struct {
	Truncated bool      `json:"truncated"`
	Files     []EnvFile `json:"files"`
}

// EnvFileEditRequest edits one env file when its content still matches
// ExpectedSHA256.
type EnvFileEditRequest struct {
	RepositoryName string `json:"repository_name,omitempty"`
	Path           string `json:"path"`
	ExpectedSHA256 string `json:"expected_sha256"`
	// ExpectedKind and ExpectedLinkTarget bind the edit to the file the user
	// reviewed: a path that now resolves to another kind or target conflicts.
	ExpectedKind       string `json:"expected_kind"`
	ExpectedLinkTarget string `json:"expected_link_target,omitempty"`
	// ExpectedTargetID, when set, must equal the listed file's TargetID.
	ExpectedTargetID string       `json:"expected_target_id,omitempty"`
	Ops              []envfile.Op `json:"ops"`
}

// EnvFileEditResponse returns the edited file, or a stable error code.
type EnvFileEditResponse struct {
	File  *EnvFile `json:"file,omitempty"`
	Code  string   `json:"code,omitempty"`
	Error string   `json:"error,omitempty"`
}

// Stable env file error codes shared by agentctl, the backend, and the web client.
const (
	EnvFileCodeConflict    = "conflict"
	EnvFileCodeNotEditable = "not_editable"
	EnvFileCodeInvalidKey  = "invalid_key"
	EnvFileCodeKeyExists   = "key_exists"
	EnvFileCodeInvalid     = "invalid_request"
	EnvFileCodeUnavailable = "unavailable"
)
