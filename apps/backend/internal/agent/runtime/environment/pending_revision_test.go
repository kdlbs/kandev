package environment

import (
	"bytes"
	"strings"
	"testing"
)

func TestPendingRevisionTracksTheCurrentSettings(t *testing.T) {
	revisions := map[string]string{fpSecretID: "rev-1"}
	record := LaunchRecord{Version: LaunchRecordVersion, Salt: fingerprintSalt,
		Keys:        Fingerprint(fpBase(), fpRevisions(revisions), fingerprintSalt),
		Definitions: Fingerprint(fpBase(), nil, fingerprintSalt)}
	revisionOf := func(record LaunchRecord, defs []Definition, r map[string]string) string {
		t.Helper()
		_, revision, ok := DiffLaunchRecordRevision(record, defs, fpRevisions(r), nil)
		if !ok || revision == "" {
			t.Fatalf("revision unavailable: ok=%v revision=%q", ok, revision)
		}
		return revision
	}

	changed := fpBase()
	changed[1].Literal = "info"
	first := revisionOf(record, changed, revisions)
	if again := revisionOf(record, changed, map[string]string{fpSecretID: "rev-1"}); again != first {
		t.Fatalf("same settings gave a new revision: %q then %q", first, again)
	}

	changedAgain := fpBase()
	changedAgain[1].Literal = "trace"
	if second := revisionOf(record, changedAgain, revisions); second == first {
		t.Fatal("a second change to the same key kept the revision")
	}
	if rotated := revisionOf(record, changed, map[string]string{fpSecretID: "rev-2"}); rotated == first {
		t.Fatal("a secret value change kept the revision")
	}

	otherSalt := bytes.Repeat([]byte{7}, len(fingerprintSalt))
	relaunched := LaunchRecord{Version: LaunchRecordVersion, Salt: otherSalt,
		Keys:        Fingerprint(fpBase(), fpRevisions(revisions), otherSalt),
		Definitions: Fingerprint(fpBase(), nil, otherSalt)}
	if next := revisionOf(relaunched, changed, revisions); next == first {
		t.Fatal("a new launch record matched the previous launch's revision")
	}
	if strings.Contains(first, "info") || strings.Contains(first, "LOG_LEVEL") {
		t.Fatalf("revision exposes a key or value: %q", first)
	}
}
