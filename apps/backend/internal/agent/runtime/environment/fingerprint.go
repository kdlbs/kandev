package environment

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// LaunchRecordVersion identifies the canonical identity format of a
// LaunchRecord. A record with another version is treated as absent.
const LaunchRecordVersion = 4

const launchRecordSaltBytes = 32

// SlotResolutionKey identifies one effective workspace slot by environment key
// and selected slot ID.
type SlotResolutionKey struct {
	Key    string
	SlotID string
}

// SlotResolution is transient evidence from one authorized workspace slot
// release: the actual workspace, target secret and nonce-derived revision from
// the same delivery snapshot. It is never serialized or logged.
type SlotResolution struct {
	WorkspaceID string
	TargetID    string
	Revision    string
}

// SlotResolutions carries transient slot delivery evidence keyed by effective
// environment key and selected slot. Callers must discard it after hashing.
type SlotResolutions map[SlotResolutionKey]SlotResolution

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
	// LaunchUserID is the authenticated account admitted for this launch.
	// It is immutable launch authority, independent of mutable session
	// attribution after the launch.
	LaunchUserID string `json:"launch_user_id,omitempty"`
	// AutomationRunID is the automation run that caused this launch, when any.
	AutomationRunID string `json:"automation_run_id,omitempty"`
}

// Valid reports whether the record has the versioned identity and digest
// material required for a trustworthy freshness comparison.
func (record LaunchRecord) Valid() bool {
	if record.Version != LaunchRecordVersion || !record.identityValid() || !record.digestsValid() {
		return false
	}
	return record.policyValid()
}

func (record LaunchRecord) identityValid() bool {
	return strings.TrimSpace(record.ExecutionID) != "" &&
		strings.TrimSpace(record.EnvironmentID) != "" &&
		len(record.Salt) == launchRecordSaltBytes
}

func (record LaunchRecord) digestsValid() bool {
	if record.Keys == nil || record.Definitions == nil || len(record.Keys) != len(record.Definitions) {
		return false
	}
	for key, digest := range record.Keys {
		if !validRecordDigest(digest) || !validRecordDigest(record.Definitions[key]) {
			return false
		}
	}
	return true
}

func (record LaunchRecord) policyValid() bool {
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

func validRecordDigest(digest string) bool {
	if len(digest) != sha256.Size*2 {
		return false
	}
	decoded, err := hex.DecodeString(digest)
	return err == nil && len(decoded) == sha256.Size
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
	return NewLaunchRecordWithSlots(definitions, revision, nil, policy)
}

// NewLaunchRecordWithSlots fingerprints definitions and the effective workspace
// slot evidence from the same launch. Missing or incomplete slot evidence fails
// capture so the session remains unknown instead of reporting a false match.
func NewLaunchRecordWithSlots(
	definitions []Definition,
	revision RevisionFunc,
	slots SlotResolutions,
	policy *ProviderPolicy,
) (LaunchRecord, error) {
	definitions = SelectSources(definitions, policy).Definitions
	salt := make([]byte, launchRecordSaltBytes)
	if _, err := rand.Read(salt); err != nil {
		return LaunchRecord{}, fmt.Errorf("generate launch record salt: %w", err)
	}
	keys, ok := fingerprintDefinitions(definitions, revision, slots, salt, true)
	if !ok {
		return LaunchRecord{}, fmt.Errorf("workspace slot fingerprint evidence is incomplete")
	}
	definitionsDigest, ok := fingerprintDefinitions(definitions, revision, slots, salt, false)
	if !ok {
		return LaunchRecord{}, fmt.Errorf("workspace slot fingerprint evidence is incomplete")
	}
	return LaunchRecord{
		Version:        LaunchRecordVersion,
		Salt:           salt,
		Keys:           keys,
		Definitions:    definitionsDigest,
		ProviderPolicy: policy,
	}, nil
}

// DiffLaunchRecord compares current definitions with a record, using the
// record's salt and provider policy, and returns the changed keys sorted by
// key.
func DiffLaunchRecord(record LaunchRecord, definitions []Definition, revision RevisionFunc) []KeyChange {
	changes, _ := DiffLaunchRecordWithSlots(record, definitions, revision, nil)
	return changes
}

// DiffLaunchRecordWithSlots compares current definitions and canonical slot
// evidence with a record. ok is false when effective slot evidence is missing
// or incomplete; callers must report an unverifiable status rather than treat
// the empty change list as current.
func DiffLaunchRecordWithSlots(
	record LaunchRecord,
	definitions []Definition,
	revision RevisionFunc,
	slots SlotResolutions,
) ([]KeyChange, bool) {
	changes, _, ok := DiffLaunchRecordRevision(record, definitions, revision, slots)
	return changes, ok
}

// DiffLaunchRecordRevision is DiffLaunchRecordWithSlots plus a revision of the
// current settings: a hash of the salted current digests. It changes whenever a
// definition or secret value changes, differs between launch records, and
// carries no key names or values.
func DiffLaunchRecordRevision(
	record LaunchRecord,
	definitions []Definition,
	revision RevisionFunc,
	slots SlotResolutions,
) ([]KeyChange, string, bool) {
	definitions = SelectSources(definitions, record.ProviderPolicy).Definitions
	current, ok := fingerprintDefinitions(definitions, revision, slots, record.Salt, true)
	if !ok {
		return nil, "", false
	}
	currentDefinitions, ok := fingerprintDefinitions(definitions, revision, slots, record.Salt, false)
	if !ok {
		return nil, "", false
	}
	changes := make([]KeyChange, 0)
	for key, digest := range current {
		recorded, exists := record.Keys[key]
		switch {
		case !exists:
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
		if _, exists := current[key]; !exists {
			changes = append(changes, KeyChange{Key: key, Change: KeyRemoved})
		}
	}
	sort.Slice(changes, func(i, j int) bool { return changes[i].Key < changes[j].Key })
	return changes, settingsRevision(record.Salt, current), true
}

func settingsRevision(salt []byte, current map[string]string) string {
	keys := make([]string, 0, len(current))
	for key := range current {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	mac := hmac.New(sha256.New, salt)
	for _, key := range keys {
		mac.Write([]byte(key))
		mac.Write([]byte{0})
		mac.Write([]byte(current[key]))
		mac.Write([]byte{0})
	}
	return hex.EncodeToString(mac.Sum(nil))
}

// EffectiveSlotDefinitions returns the winning slot-backed definitions that
// Fingerprint will include, after applying the provider policy and the same
// source selection rules. Excluded, overridden and unused slot definitions are
// absent so they cannot contribute or invalidate comparison evidence.
func EffectiveSlotDefinitions(definitions []Definition, policy *ProviderPolicy) []Definition {
	filtered := EffectiveIndexedDefinitions(SelectSources(definitions, policy).Definitions)
	ordered := userManageableDefinitions(filtered)
	buckets := bucketDefinitions(ordered)
	result := make([]Definition, 0)
	for _, defs := range buckets {
		for _, group := range winningGroups(buildIdentityGroups(defs)) {
			if group.definition.WorkspaceSecretSlotID == "" ||
				!UserManageableOrigin(group.definition.Origin) ||
				strings.TrimSpace(group.definition.Key) == "" {
				continue
			}
			result = append(result, group.definition)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Key != result[j].Key {
			return result[i].Key < result[j].Key
		}
		if result[i].WorkspaceSecretSlotID != result[j].WorkspaceSecretSlotID {
			return result[i].WorkspaceSecretSlotID < result[j].WorkspaceSecretSlotID
		}
		return definitionLess(result[i], result[j])
	})
	return result
}

// Fingerprint returns one digest per key of the user-manageable definitions.
// A digest covers the identities and origins that win selection for the key,
// or every contributing identity when selection rejects the key.
func Fingerprint(definitions []Definition, revision RevisionFunc, salt []byte) map[string]string {
	result, _ := fingerprintDefinitions(definitions, revision, nil, salt, revision != nil)
	return result
}

// FingerprintWithSlots returns the digest map for the selected definitions and
// slot evidence using the supplied salt. includeRevisions selects the full
// digest that also covers secret value revisions.
func FingerprintWithSlots(
	definitions []Definition,
	revision RevisionFunc,
	slots SlotResolutions,
	salt []byte,
	includeRevisions bool,
) (map[string]string, bool) {
	return fingerprintDefinitions(definitions, revision, slots, salt, includeRevisions)
}

func userManageableDefinitions(definitions []Definition) []Definition {
	ordered := make([]Definition, 0, len(definitions))
	for _, definition := range definitions {
		if UserManageableOrigin(definition.Origin) && strings.TrimSpace(definition.Key) != "" {
			ordered = append(ordered, definition)
		}
	}
	sort.SliceStable(ordered, func(i, j int) bool { return definitionLess(ordered[i], ordered[j]) })
	return ordered
}

func bucketDefinitions(ordered []Definition) map[string][]Definition {
	buckets := make(map[string][]Definition, len(ordered))
	for _, definition := range ordered {
		buckets[definition.Key] = append(buckets[definition.Key], definition)
	}
	return buckets
}

func fingerprintDefinitions(
	definitions []Definition,
	revision RevisionFunc,
	slots SlotResolutions,
	salt []byte,
	includeRevisions bool,
) (map[string]string, bool) {
	definitions = EffectiveIndexedDefinitions(definitions)
	buckets := bucketDefinitions(userManageableDefinitions(definitions))
	result := make(map[string]string, len(buckets))
	for key, defs := range buckets {
		canonical, ok := canonicalIdentity(winningGroups(buildIdentityGroups(defs)), revision, slots, includeRevisions)
		if !ok {
			return nil, false
		}
		mac := hmac.New(sha256.New, salt)
		mac.Write([]byte(canonical))
		result[key] = hex.EncodeToString(mac.Sum(nil))
	}
	return result, true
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

func canonicalIdentity(
	groups []*identityGroup,
	revision RevisionFunc,
	slots SlotResolutions,
	includeRevisions bool,
) (string, bool) {
	parts := make([]string, 0, len(groups))
	for _, group := range groups {
		definition := group.definition
		identity := definitionIdentity(definition)
		if definition.WorkspaceSecretSlotID != "" {
			evidence, ok := slots[SlotResolutionKey{Key: definition.Key, SlotID: definition.WorkspaceSecretSlotID}]
			if !ok || evidence.WorkspaceID == "" || evidence.TargetID == "" ||
				(includeRevisions && evidence.Revision == "") {
				return "", false
			}
			identity += "\x00" + slotEvidenceEncoding(identity, definition.WorkspaceSecretSlotID, evidence, includeRevisions)
		} else if definition.IsSecret() && includeRevisions && revision != nil {
			identity += "@" + revision(definition)
		}
		for _, origin := range sortedOriginSet(group.origins) {
			parts = append(parts, origin+"\x00"+identity)
		}
	}
	sort.Strings(parts)
	return strings.Join(parts, "\x01"), true
}

func slotEvidenceEncoding(sourceIdentity, slotID string, evidence SlotResolution, includeRevision bool) string {
	fields := []string{"slot-v4", sourceIdentity, evidence.WorkspaceID, slotID, evidence.TargetID}
	if includeRevision {
		fields = append(fields, evidence.Revision)
	}
	var b strings.Builder
	for _, field := range fields {
		b.WriteString(strconv.Itoa(len(field)))
		b.WriteByte(':')
		b.WriteString(field)
		b.WriteByte('|')
	}
	return b.String()
}
