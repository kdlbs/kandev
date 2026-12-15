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
const LaunchRecordVersion = 1

const launchRecordSaltBytes = 32

// Key change kinds reported by DiffLaunchRecord.
const (
	KeyAdded   = "added"
	KeyRemoved = "removed"
	KeyChanged = "changed"
)

// LaunchRecord fingerprints the user-manageable environment one launch
// received. Keys maps each environment key to a salted HMAC of its winning
// source identities; it never holds a value, a literal, or a secret ID.
type LaunchRecord struct {
	Version int               `json:"version"`
	Salt    []byte            `json:"salt"`
	Keys    map[string]string `json:"keys"`
}

// KeyChange names one key whose definition differs from a LaunchRecord.
type KeyChange struct {
	Key    string
	Change string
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

// NewLaunchRecord fingerprints definitions with a fresh random salt.
func NewLaunchRecord(definitions []Definition, revision RevisionFunc) (LaunchRecord, error) {
	salt := make([]byte, launchRecordSaltBytes)
	if _, err := rand.Read(salt); err != nil {
		return LaunchRecord{}, fmt.Errorf("generate launch record salt: %w", err)
	}
	return LaunchRecord{Version: LaunchRecordVersion, Salt: salt, Keys: Fingerprint(definitions, revision, salt)}, nil
}

// DiffLaunchRecord compares current definitions with a record, using the
// record's salt, and returns the changed keys sorted by key.
func DiffLaunchRecord(record LaunchRecord, definitions []Definition, revision RevisionFunc) []KeyChange {
	current := Fingerprint(definitions, revision, record.Salt)
	changes := make([]KeyChange, 0)
	for key, digest := range current {
		recorded, ok := record.Keys[key]
		switch {
		case !ok:
			changes = append(changes, KeyChange{Key: key, Change: KeyAdded})
		case recorded != digest:
			changes = append(changes, KeyChange{Key: key, Change: KeyChanged})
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
