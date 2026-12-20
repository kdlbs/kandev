package environment

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
)

// LaunchRecordVersion identifies the canonical identity format of a
// LaunchRecord. A record with another version is treated as absent.
const LaunchRecordVersion = 3

const launchRecordSaltBytes = 32

// Key change kinds reported by DiffLaunchRecord.
const (
	KeyAdded   = "added"
	KeyRemoved = "removed"
	KeyChanged = "changed"
)

// Causes of a KeyChanged change.
const (
	// CauseDefinition: a binding target, literal, slot, or winning source changed.
	CauseDefinition = "definition"
	// CauseSecretValue: only the value of a secret behind the key changed.
	CauseSecretValue = "secret_value"
)

// LaunchRecord fingerprints the user-manageable environment one launch
// received. Keys maps each environment key to a salted HMAC of its winning
// source identities and secret value revisions; Definitions holds the same
// digest without value revisions. It never holds a value, a literal, or a
// secret ID.
type LaunchRecord struct {
	Version       int               `json:"version"`
	ExecutionID   string            `json:"execution_id"`
	EnvironmentID string            `json:"environment_id"`
	Salt          []byte            `json:"salt"`
	Keys          map[string]string `json:"keys"`
	Definitions   map[string]string `json:"definitions"`
	// ProviderPolicy is the provider-credential filter the launch applied to
	// its definitions; a comparison applies it to current definitions too.
	ProviderPolicy *ProviderPolicy `json:"provider_policy,omitempty"`
}

// Valid reports whether the record has the versioned identity and digest
// material required for a trustworthy freshness comparison.
func (record LaunchRecord) Valid() bool {
	if record.Version != LaunchRecordVersion || strings.TrimSpace(record.ExecutionID) == "" ||
		strings.TrimSpace(record.EnvironmentID) == "" || len(record.Salt) != launchRecordSaltBytes ||
		record.Keys == nil || record.Definitions == nil {
		return false
	}
	if record.ProviderPolicy == nil {
		return true
	}
	switch record.ProviderPolicy.Mode {
	case ProviderPolicyAgentLiteralsFirst, ProviderPolicyExecutorOwned, ProviderPolicyProxy:
		return true
	default:
		return false
	}
}

// KeyChange names one key whose definition differs from a LaunchRecord.
// Cause is set only on KeyChanged.
type KeyChange struct {
	Key    string
	Change string
	Cause  string
}

// RevisionFunc returns the stored value revision of a secret-backed
// definition. A rename leaves the revision unchanged; a value write changes it.
type RevisionFunc func(Definition) string

// UserManageableOrigin reports whether users edit an origin's definitions
// through repository bindings or profiles. Managed origins are recomputed at
// every launch and are not part of a LaunchRecord.
func UserManageableOrigin(origin string) bool {
	return origin == OriginExecutorProfile || origin == OriginAgentProfile ||
		strings.HasPrefix(origin, OriginRepositoryPrefix)
}

// NewLaunchRecord fingerprints definitions, filtered by the launch's provider
// policy, with a fresh random salt.
func NewLaunchRecord(definitions []Definition, revision RevisionFunc, policy *ProviderPolicy) (LaunchRecord, error) {
	definitions = SelectSources(definitions, policy).Definitions
	salt := make([]byte, launchRecordSaltBytes)
	if _, err := rand.Read(salt); err != nil {
		return LaunchRecord{}, fmt.Errorf("generate launch record salt: %w", err)
	}
	return LaunchRecord{
		Version:        LaunchRecordVersion,
		Salt:           salt,
		Keys:           Fingerprint(definitions, revision, salt),
		Definitions:    Fingerprint(definitions, nil, salt),
		ProviderPolicy: policy,
	}, nil
}

// DiffLaunchRecord compares current definitions with a record, using the
// record's salt and provider policy, and returns the changed keys sorted by
// key.
func DiffLaunchRecord(record LaunchRecord, definitions []Definition, revision RevisionFunc) []KeyChange {
	definitions = SelectSources(definitions, record.ProviderPolicy).Definitions
	current := Fingerprint(definitions, revision, record.Salt)
	currentDefinitions := Fingerprint(definitions, nil, record.Salt)
	changes := make([]KeyChange, 0)
	for key, digest := range current {
		recorded, ok := record.Keys[key]
		switch {
		case !ok:
			changes = append(changes, KeyChange{Key: key, Change: KeyAdded})
		case recorded != digest:
			cause := CauseDefinition
			if record.Definitions[key] == currentDefinitions[key] {
				cause = CauseSecretValue
			}
			changes = append(changes, KeyChange{Key: key, Change: KeyChanged, Cause: cause})
		}
	}
	for key := range record.Keys {
		if _, ok := current[key]; !ok {
			changes = append(changes, KeyChange{Key: key, Change: KeyRemoved})
		}
	}
	sort.Slice(changes, func(i, j int) bool { return changes[i].Key < changes[j].Key })
	return changes
}

// Fingerprint returns one digest per key of the user-manageable definitions.
// A digest covers the identities and origins that win selection for the key,
// or every contributing identity when selection rejects the key.
func Fingerprint(definitions []Definition, revision RevisionFunc, salt []byte) map[string]string {
	ordered := make([]Definition, 0, len(definitions))
	for _, definition := range definitions {
		if UserManageableOrigin(definition.Origin) && strings.TrimSpace(definition.Key) != "" {
			ordered = append(ordered, definition)
		}
	}
	sort.SliceStable(ordered, func(i, j int) bool { return definitionLess(ordered[i], ordered[j]) })
	buckets := make(map[string][]Definition, len(ordered))
	for _, definition := range ordered {
		buckets[definition.Key] = append(buckets[definition.Key], definition)
	}
	result := make(map[string]string, len(buckets))
	for key, defs := range buckets {
		canonical := canonicalIdentity(winningGroups(buildIdentityGroups(defs)), revision)
		mac := hmac.New(sha256.New, salt)
		mac.Write([]byte(canonical))
		result[key] = hex.EncodeToString(mac.Sum(nil))
	}
	return result
}

func winningGroups(groups []*identityGroup) []*identityGroup {
	if len(groups) == 1 || hasSecretBackedGroup(groups) {
		return groups
	}
	winner, _, ambiguous := strongestGroup(groups)
	if ambiguous {
		return groups
	}
	return []*identityGroup{winner}
}

func canonicalIdentity(groups []*identityGroup, revision RevisionFunc) string {
	parts := make([]string, 0, len(groups))
	for _, group := range groups {
		identity := definitionIdentity(group.definition)
		if group.definition.IsSecret() && revision != nil {
			identity += "@" + revision(group.definition)
		}
		for _, origin := range sortedOriginSet(group.origins) {
			parts = append(parts, origin+"\x00"+identity)
		}
	}
	sort.Strings(parts)
	return strings.Join(parts, "\x01")
}
