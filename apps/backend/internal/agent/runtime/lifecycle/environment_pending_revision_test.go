package lifecycle

import (
	"context"
	"testing"
)

func TestTaskEnvironmentPendingRevisionFollowsTheCurrentSettings(t *testing.T) {
	m, _, store, req := launchRecordManager(t)
	recordLaunch(t, m, req)
	revisionNow := func() string {
		t.Helper()
		changes, revision, recorded, err := m.TaskEnvironmentPendingWithRevision(context.Background(), "session-1", req)
		if err != nil || !recorded || len(changes) == 0 || revision == "" {
			t.Fatalf("pending: changes=%v revision=%q recorded=%v err=%v", changes, revision, recorded, err)
		}
		return revision
	}

	store.revisions["s1"] = "r2"
	first := revisionNow()
	if again := revisionNow(); again != first {
		t.Fatalf("unchanged settings: revision %q then %q", first, again)
	}
	store.revisions["s1"] = "r3"
	if second := revisionNow(); second == first {
		t.Fatal("a second secret change kept the revision")
	}
}
