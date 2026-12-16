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
