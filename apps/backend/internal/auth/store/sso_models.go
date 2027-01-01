package store

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
	"time"
)

type SSOProviderBinding struct {
	ID                    string        `db:"id"`
	PluginID              string        `db:"plugin_id"`
	ProviderID            string        `db:"provider_id"`
	Issuer                string        `db:"issuer"`
	AuthorizationEndpoint string        `db:"authorization_endpoint"`
	CanonicalOrigin       string        `db:"canonical_origin"`
	ClientID              string        `db:"client_id"`
	GroupClaim            string        `db:"group_claim"`
	DefaultRole           string        `db:"default_role"`
	AdmissionDomains      []string      `db:"-"`
	AdmissionGroups       []string      `db:"-"`
	RoleRules             []SSORoleRule `db:"-"`
	TrustUnverifiedEmail  bool          `db:"trust_unverified_email"`
	SyncRole              bool          `db:"sync_role"`
	ClientSecretRef       string        `db:"client_secret_ref"`
	OrgID                 string        `db:"org_id"`
	ScopeKind             string        `db:"scope_kind"`
	PackageDigest         string        `db:"package_digest"`
	Revision              int64         `db:"revision"`
	Enabled               bool          `db:"enabled"`
	Suspended             bool          `db:"suspended"`
	PendingWriteID        string        `db:"pending_write_id"`
	PendingWriteRevision  int64         `db:"pending_write_revision"`
	ConfigSHA256          string        `db:"config_sha256"`
	ApprovedDigest        string        `db:"approved_digest"`
	CoverageSHA256        string        `db:"coverage_sha256"`
	SlotRevision          string        `db:"slot_revision"`
}

// SSORequiredGroups returns the exact sorted group union that coverage
// approval binds: admission groups plus every administrator and unit rule.
func SSORequiredGroups(admissionGroups []string, rules []SSORoleRule) []string {
	seen := make(map[string]struct{}, len(admissionGroups)+len(rules))
	out := make([]string, 0, len(admissionGroups)+len(rules))
	add := func(group string) {
		if group == "" {
			return
		}
		if _, ok := seen[group]; ok {
			return
		}
		seen[group] = struct{}{}
		out = append(out, group)
	}
	for _, group := range admissionGroups {
		add(group)
	}
	for _, rule := range rules {
		add(rule.Group)
	}
	sort.Strings(out)
	return out
}

// SSOCoverageSHA256 hashes the canonical JSON group array. Empty approval is
// represented by an empty stored string, never by a digest of an empty array.
func SSOCoverageSHA256(admissionGroups []string, rules []SSORoleRule) string {
	encoded, err := json.Marshal(SSORequiredGroups(admissionGroups, rules))
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}

// SSOCoverageApproved reports whether the stored approval digest equals the
// exact group union currently selected by the binding policy.
func SSOCoverageApproved(binding SSOProviderBinding) bool {
	if binding.CoverageSHA256 == "" {
		return false
	}
	return binding.CoverageSHA256 == SSOCoverageSHA256(binding.AdmissionGroups, binding.RoleRules)
}

// SSOCoverageMatchesJSON checks approval against raw persisted binding JSON.
func SSOCoverageMatchesJSON(groupsJSON, rulesJSON, coverage string) bool {
	if coverage == "" {
		return false
	}
	var groups []string
	var rules []SSORoleRule
	if err := json.Unmarshal([]byte(groupsJSON), &groups); err != nil {
		return false
	}
	if err := json.Unmarshal([]byte(rulesJSON), &rules); err != nil {
		return false
	}
	return coverage == SSOCoverageSHA256(groups, rules)
}

type SSORoleRule struct {
	ID     string `json:"id,omitempty"`
	Group  string `json:"group"`
	Role   string `json:"role"`
	UnitID string `json:"unit_id,omitempty"`
}

type SSOAttemptIntent string

const (
	SSOAttemptSignIn  SSOAttemptIntent = "signin"
	SSOAttemptConnect SSOAttemptIntent = "connect"
)

type SSOAttempt struct {
	ID                   string
	BindingID            string
	StateSHA256          string
	BrowserSHA256        string
	Intent               SSOAttemptIntent
	BindingRevision      int64
	PackageDigest        string
	RuntimeGeneration    uint64
	Nonce                string
	ExpiresAt            time.Time
	BrowserGeneration    int64
	PredecessorSessionID string
	PredecessorUserID    string
	CredentialRevision   string
	AnonymousMarker      string
	ConsumedAt           *time.Time
	Status               string
	StartSequence        int64
}

type SSOLink struct {
	ID                   string    `db:"id"`
	BindingID            string    `db:"binding_id"`
	Issuer               string    `db:"issuer"`
	Subject              string    `db:"subject"`
	UserID               string    `db:"user_id"`
	MappedOrgAdmin       bool      `db:"mapped_org_admin"`
	CredentialProvenance string    `db:"credential_provenance"`
	CreatedAt            time.Time `db:"created_at"`
	LinkGeneration       int64     `db:"link_generation"`
	LastSequence         int64     `db:"last_sequence"`
}

type SSOAuditEvent struct {
	ID              string
	OperationID     string
	ActorUserID     string
	Kind            string
	BindingID       string
	UserID          string
	Outcome         string
	CreatedAt       time.Time
	BindingRevision int64
	Sequence        int64
	TenantID        string
	ReasonCode      string
	SourceIDsJSON   string
	RoleChangesJSON string
}

type SSOUserWatermark struct {
	UserID       string `db:"user_id"`
	Generation   int64  `db:"generation"`
	LastSequence int64  `db:"last_sequence"`
}
