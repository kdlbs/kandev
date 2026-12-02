// Package store persists installed plugin records to the filesystem, as
// described in docs/plans/plugins/GRPC-CONTRACT.md §6 ("Package format").
//
// Managed plugins (runtime.type: binary) are gRPC subprocesses spawned by
// kandev — there is no credential machinery here anymore (no api_key, no
// webhook_secret, no HMAC). Auth is the spawn relationship itself plus the
// go-plugin handshake and AutoMTLS. A Record instead tracks where the
// package was extracted to on disk (InstallPath), which version is
// installed, whether the package was signed, and best-effort restart
// bookkeeping for the runtime manager's supervision loop.
package store

import (
	"errors"
	"time"

	"github.com/kandev/kandev/internal/plugins/manifest"
)

// Status values for a plugin registration, per the state machine in
// docs/specs/plugins/requirements/plugins.md ("State machine").
const (
	StatusRegistered  = "registered"
	StatusActive      = "active"
	StatusError       = "error"
	StatusDisabled    = "disabled"
	StatusUninstalled = "uninstalled"
)

// ErrNotFound is returned by Get, Delete, GetConfig, and SetConfig when no
// record exists for the id.
var ErrNotFound = errors.New("plugin not found")

// Record is a stored plugin installation: the manifest extracted from the
// package, plus the runtime fields kandev manages. Manifest.Version is the
// authoritative installed version (accessible as Record.Version via
// embedding); InstallPath is where pkgtar.Install extracted the package
// (destRoot/<id>/<version>).
type Record struct {
	manifest.Manifest `yaml:",inline"`

	Status string `yaml:"status" json:"status"`
	// InstallationID is a Host-minted opaque principal for the installed
	// plugin. It is persisted with the record and never derived from the
	// plugin id, package digest, workspace, or install path.
	InstallationID string `yaml:"installation_id,omitempty" json:"installation_id,omitempty"`
	// AgentToolPolicyVersion is a Host-minted opaque boundary for exact
	// automation tool approvals. It changes on every installation replacement
	// and admitted configuration save, so earlier approvals require review.
	// It is preserved across restarts and status-only enable/disable.
	AgentToolPolicyVersion string `yaml:"agent_tool_policy_version,omitempty" json:"agent_tool_policy_version,omitempty"`
	PackageDigest          string `yaml:"package_digest,omitempty" json:"package_digest,omitempty"`
	InstallPath            string `yaml:"install_path" json:"install_path"`
	Signed                 bool   `yaml:"signed" json:"signed"`
	// AutoUpdate is the operator's per-plugin auto-update override. It is a
	// tri-state: nil means "inherit the instance-wide default"
	// (Service.AutoUpdateDefault), true forces auto-update on for this plugin,
	// and false forces it off — either override wins over the global default.
	// Persisted so the choice survives restart and, unlike Status, is carried
	// over verbatim when a plugin is upgraded in place (see Service.Install).
	AutoUpdate *bool `yaml:"auto_update,omitempty" json:"auto_update,omitempty"`
	// AllowInsecureHTTP is the instance administrator's per-plugin opt-in for
	// plain-HTTP plugin repository clone URLs. It is host-managed policy, not
	// manifest data: it survives in-place upgrades while the plugin still
	// declares repository_providers and is removed with the installation.
	AllowInsecureHTTP bool       `yaml:"allow_insecure_http,omitempty" json:"allow_insecure_http"`
	InstalledAt       time.Time  `yaml:"installed_at" json:"installed_at"`
	RestartCount      int        `yaml:"restart_count" json:"restart_count"`
	LastError         string     `yaml:"last_error,omitempty" json:"last_error,omitempty"`
	LastErrorAt       *time.Time `yaml:"last_error_at,omitempty" json:"last_error_at,omitempty"`
}

// Store is the persistence interface for plugin installations and their
// operator-editable config.
type Store interface {
	List() ([]*Record, error)
	Get(id string) (*Record, error)
	Save(record *Record) error
	Delete(id string) error
	GetConfig(id string) (map[string]any, error)
	SetConfig(id string, config map[string]any) error
}

// _ compile-time asserts that FSStore (fs_store.go) implements Store.
var _ Store = (*FSStore)(nil)
