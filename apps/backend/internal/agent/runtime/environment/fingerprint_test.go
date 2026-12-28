package environment

import (
	"encoding/json"
	"strings"
	"testing"
)

var fingerprintSalt = []byte("0123456789abcdef0123456789abcdef")

const (
	fpRepoOrigin = OriginRepositoryPrefix + "api"
	fpSecretID   = "secret-api-url"
)

func fpRevisions(revisions map[string]string) RevisionFunc {
	return func(definition Definition) string { return revisions[definition.SecretID] }
}

func fpBase() []Definition {
	return []Definition{
		{Key: "API_URL", SecretID: fpSecretID, Origin: fpRepoOrigin, WorkspaceID: "ws"},
		{Key: "LOG_LEVEL", Literal: "debug", Origin: OriginExecutorProfile},
		{Key: "MODEL_HINT", Literal: "fast", Origin: OriginAgentProfile},
		{Key: "KANDEV_TASK_ID", Literal: "task-1", Origin: OriginManagedRuntime},
	}
}

func TestFingerprintIgnoresManagedOriginsAndInputOrder(t *testing.T) {
	revision := fpRevisions(map[string]string{fpSecretID: "rev-1"})
	defs := fpBase()
	reversed := []Definition{defs[3], defs[2], defs[1], defs[0]}

	a := Fingerprint(defs, revision, fingerprintSalt)
	b := Fingerprint(reversed, revision, fingerprintSalt)

	if len(a) != 3 {
		t.Fatalf("fingerprint keys = %v, want 3 user-manageable keys", a)
	}
	if _, ok := a["KANDEV_TASK_ID"]; ok {
		t.Fatal("managed runtime key must not be fingerprinted")
	}
	for key, digest := range a {
		if b[key] != digest {
			t.Fatalf("digest for %s depends on input order", key)
		}
	}
}

func TestDiffLaunchRecordReportsOnlyTheChangedKey(t *testing.T) {
	revisions := map[string]string{fpSecretID: "rev-1"}
	record := LaunchRecord{Version: LaunchRecordVersion, Salt: fingerprintSalt,
		Keys:        Fingerprint(fpBase(), fpRevisions(revisions), fingerprintSalt),
		Definitions: Fingerprint(fpBase(), nil, fingerprintSalt)}

	cases := []struct {
		name   string
		mutate func([]Definition, map[string]string) []Definition
		want   []KeyChange
	}{
		{"unchanged", func(d []Definition, _ map[string]string) []Definition { return d }, nil},
		{"literal value", func(d []Definition, _ map[string]string) []Definition {
			d[1].Literal = "info"
			return d
		}, []KeyChange{{Key: "LOG_LEVEL", Change: KeyChanged, Cause: CauseDefinition}}},
		{"binding target", func(d []Definition, _ map[string]string) []Definition {
			d[0].SecretID = "secret-other"
			return d
		}, []KeyChange{{Key: "API_URL", Change: KeyChanged, Cause: CauseDefinition}}},
		{"secret value", func(d []Definition, r map[string]string) []Definition {
			r[fpSecretID] = "rev-2"
			return d
		}, []KeyChange{{Key: "API_URL", Change: KeyChanged, Cause: CauseSecretValue}}},
		{"winning origin", func(d []Definition, _ map[string]string) []Definition {
			d[2].Origin = OriginExecutorProfile
			return d
		}, []KeyChange{{Key: "MODEL_HINT", Change: KeyChanged, Cause: CauseDefinition}}},
		{"added and removed", func(d []Definition, _ map[string]string) []Definition {
			d[1].Key = "NEW_KEY"
			return d
		}, []KeyChange{{Key: "LOG_LEVEL", Change: KeyRemoved}, {Key: "NEW_KEY", Change: KeyAdded}}},
		{"managed change", func(d []Definition, _ map[string]string) []Definition {
			d[3].Literal = "task-2"
			return d
		}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := map[string]string{fpSecretID: revisions[fpSecretID]}
			got := DiffLaunchRecord(record, tc.mutate(fpBase(), r), fpRevisions(r))
			if len(got) != len(tc.want) {
				t.Fatalf("changes = %v, want %v", got, tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Fatalf("changes = %v, want %v", got, tc.want)
				}
			}
		})
	}
}

func TestFingerprintIgnoresShadowedLowerTierChanges(t *testing.T) {
	defs := []Definition{
		{Key: "LOG_LEVEL", Literal: "debug", Origin: OriginExecutorProfile},
		{Key: "LOG_LEVEL", Literal: "trace", Origin: OriginAgentProfile},
	}
	before := Fingerprint(defs, nil, fingerprintSalt)
	defs[1].Literal = "warn"
	after := Fingerprint(defs, nil, fingerprintSalt)
	if before["LOG_LEVEL"] != after["LOG_LEVEL"] {
		t.Fatal("a change to an overridden agent profile literal must not change the digest")
	}
}

func TestNewLaunchRecordHoldsNoValuesOrSecretIDs(t *testing.T) {
	record, err := NewLaunchRecord(fpBase(), fpRevisions(map[string]string{fpSecretID: "rev-1"}), nil)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"debug", "fast", fpSecretID, "rev-1"} {
		if strings.Contains(string(encoded), forbidden) {
			t.Fatalf("launch record contains %q: %s", forbidden, encoded)
		}
	}
	if len(record.Definitions) != len(record.Keys) {
		t.Fatalf("definition digests = %d, want one per key (%d)", len(record.Definitions), len(record.Keys))
	}
	if record.Version != LaunchRecordVersion || len(record.Salt) != launchRecordSaltBytes {
		t.Fatalf("record version or salt invalid: %+v", record)
	}
}

func TestLaunchRecordValidRequiresCompleteDigests(t *testing.T) {
	record, err := NewLaunchRecord(fpBase(), fpRevisions(map[string]string{fpSecretID: "rev-1"}), nil)
	if err != nil {
		t.Fatal(err)
	}
	record.ExecutionID = "execution-1"
	record.EnvironmentID = "environment-1"
	if !record.Valid() {
		t.Fatal("fresh record must be valid")
	}
	missingDefinition := record
	missingDefinition.Definitions = map[string]string{}
	if missingDefinition.Valid() {
		t.Fatal("record with missing definition digests must be invalid")
	}
	truncated := record
	truncated.Keys = map[string]string{"API_URL": "abcd"}
	if truncated.Valid() {
		t.Fatal("record with truncated digests must be invalid")
	}
	legacy := record
	legacy.Version = 3
	if legacy.Valid() {
		t.Fatal("legacy version must be invalid")
	}
}

func TestEffectiveSlotDefinitionsAppliesPolicyAndSourceSelection(t *testing.T) {
	slotDefs := []Definition{
		{Key: "SELECTED", WorkspaceSecretSlotID: "slot-selected", WorkspaceID: "ws", Origin: OriginExecutorProfile},
		{Key: "PROVIDER_KEY", WorkspaceSecretSlotID: "slot-provider", WorkspaceID: "ws", Origin: OriginExecutorProfile},
		{Key: "PROVIDER_AGENT", WorkspaceSecretSlotID: "slot-provider-agent", WorkspaceID: "ws", Origin: OriginAgentProfile},
		{Key: "LITERAL", Literal: "unused", WorkspaceID: "ws", Origin: OriginExecutorProfile},
		{Key: "MERGED", WorkspaceSecretSlotID: "slot-merged", WorkspaceID: "ws", Origin: OriginAgentProfile},
		{Key: "MERGED", WorkspaceSecretSlotID: "slot-merged", WorkspaceID: "ws", Origin: OriginExecutorProfile},
	}
	selected := EffectiveSlotDefinitions(slotDefs, &ProviderPolicy{Mode: ProviderPolicyProxy, Keys: []string{"PROVIDER_KEY", "PROVIDER_AGENT"}})
	if len(selected) != 2 {
		t.Fatalf("effective slots = %+v, want SELECTED and MERGED", selected)
	}
	keys := map[string]string{}
	for _, definition := range selected {
		keys[definition.Key] = definition.WorkspaceSecretSlotID
	}
	if keys["SELECTED"] != "slot-selected" || keys["MERGED"] != "slot-merged" {
		t.Fatalf("effective slots = %+v", selected)
	}
}

func TestSlotEvidenceDistinguishesTargetFromRevision(t *testing.T) {
	defs := []Definition{{Key: "TOKEN", WorkspaceSecretSlotID: "slot-a", Origin: OriginExecutorProfile}}
	key := SlotResolutionKey{Key: "TOKEN", SlotID: "slot-a"}
	base := SlotResolution{WorkspaceID: "ws-a", TargetID: "secret-a", Revision: "rev-1"}
	record, err := NewLaunchRecordWithSlots(defs, nil, SlotResolutions{key: base}, nil)
	if err != nil {
		t.Fatal(err)
	}
	record.ExecutionID, record.EnvironmentID = "execution-1", "environment-1"
	if changes, ok := DiffLaunchRecordWithSlots(record, defs, nil, SlotResolutions{key: base}); !ok || len(changes) != 0 {
		t.Fatalf("unchanged slot = %+v, %v", changes, ok)
	}
	repointed := base
	repointed.TargetID = "secret-b"
	changes, ok := DiffLaunchRecordWithSlots(record, defs, nil, SlotResolutions{key: repointed})
	if !ok || len(changes) != 1 || changes[0].Cause != CauseDefinition {
		t.Fatalf("repointed slot = %+v, %v, want definition change", changes, ok)
	}
	rotated := base
	rotated.Revision = "rev-2"
	changes, ok = DiffLaunchRecordWithSlots(record, defs, nil, SlotResolutions{key: rotated})
	if !ok || len(changes) != 1 || changes[0].Cause != CauseSecretValue {
		t.Fatalf("rotated slot = %+v, %v, want secret_value change", changes, ok)
	}
	missing := SlotResolutions{key: {WorkspaceID: "ws-a", TargetID: "secret-a"}}
	if _, ok := DiffLaunchRecordWithSlots(record, defs, nil, missing); ok {
		t.Fatal("missing slot revision evidence must be unverifiable")
	}
	moved := base
	moved.WorkspaceID = "ws-b"
	changes, ok = DiffLaunchRecordWithSlots(record, defs, nil, SlotResolutions{key: moved})
	if !ok || len(changes) != 1 || changes[0].Cause != CauseDefinition {
		t.Fatalf("workspace move = %+v, %v, want definition change", changes, ok)
	}
}

func TestFingerprintIndexedGitSelectionTracksOnlyIncludedCompleteEntries(t *testing.T) {
	slot := Definition{Key: "GIT_CONFIG_VALUE_0", WorkspaceSecretSlotID: "slot-0", Origin: OriginExecutorProfile}
	excluded := []Definition{
		{Key: "GIT_CONFIG_COUNT", Literal: "0", Origin: OriginExecutorProfile},
		{Key: "GIT_CONFIG_KEY_0", Literal: "http.version", Origin: OriginExecutorProfile},
		slot,
	}
	digests := Fingerprint(excluded, nil, fingerprintSalt)
	if _, ok := digests["GIT_CONFIG_KEY_0"]; ok {
		t.Fatal("entry beyond GIT_CONFIG_COUNT must not be fingerprinted")
	}
	if _, ok := digests["GIT_CONFIG_VALUE_0"]; ok {
		t.Fatal("slot beyond GIT_CONFIG_COUNT must not be fingerprinted")
	}
	if slots := EffectiveSlotDefinitions(excluded, nil); len(slots) != 0 {
		t.Fatalf("unused indexed slot evidence = %+v, want none", slots)
	}

	included := []Definition{
		{Key: "GIT_CONFIG_COUNT", Literal: "1", Origin: OriginExecutorProfile},
		{Key: "GIT_CONFIG_KEY_0", Literal: "http.version", Origin: OriginExecutorProfile},
		slot,
	}
	if slots := EffectiveSlotDefinitions(included, nil); len(slots) != 1 || slots[0].WorkspaceSecretSlotID != "slot-0" {
		t.Fatalf("included indexed slot evidence = %+v", slots)
	}
	key := SlotResolutionKey{Key: "GIT_CONFIG_VALUE_0", SlotID: "slot-0"}
	evidence := SlotResolutions{key: {WorkspaceID: "ws", TargetID: "target-a", Revision: "rev-1"}}
	withSlot, ok := FingerprintWithSlots(included, nil, evidence, fingerprintSalt, true)
	if !ok {
		t.Fatal("included complete indexed slot must be fingerprintable")
	}
	if _, exists := withSlot["GIT_CONFIG_VALUE_0"]; !exists {
		t.Fatal("included indexed slot key missing from fingerprint")
	}

	incomplete := []Definition{
		{Key: "GIT_CONFIG_COUNT", Literal: "1", Origin: OriginExecutorProfile},
		slot,
	}
	if slots := EffectiveSlotDefinitions(incomplete, nil); len(slots) != 0 {
		t.Fatalf("incomplete indexed entry evidence = %+v, want none", slots)
	}
	if _, ok := FingerprintWithSlots(incomplete, nil, nil, fingerprintSalt, false); !ok {
		t.Fatal("incomplete indexed slot must not require evidence")
	}

	secretCount := []Definition{
		{Key: "GIT_CONFIG_COUNT", WorkspaceSecretSlotID: "count-slot", Origin: OriginExecutorProfile},
		{Key: "GIT_CONFIG_KEY_0", Literal: "http.version", Origin: OriginExecutorProfile},
		slot,
	}
	if slots := EffectiveSlotDefinitions(secretCount, nil); len(slots) != 2 {
		t.Fatalf("unknown secret count must retain eligible slots, got %+v", slots)
	}
}

func TestDifferencesOnlyRecordUsesVersionOlderReadersReject(t *testing.T) {
	record, err := NewLaunchRecord([]Definition{{Key: "TOKEN", Literal: "value", Origin: OriginExecutorProfile}}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	record.ExecutionID, record.EnvironmentID = "execution-1", "environment-1"

	carried := record.AsDifferencesOnly()
	if !carried.Valid() || !carried.DifferencesOnly || carried.Version == LaunchRecordVersion {
		t.Fatalf("carried record = %+v, want a valid record that a reader of version %d treats as absent", carried, LaunchRecordVersion)
	}
	carried.Version = LaunchRecordVersion
	if carried.Valid() {
		t.Fatal("a differences-only record was accepted in the version that certifies matches")
	}
}
