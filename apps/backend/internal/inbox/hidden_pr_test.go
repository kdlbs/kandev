package inbox

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
)

type prResolverStub struct {
	revision   string
	available  bool
	visible    map[string]struct{}
	visibleErr error
}

func (s prResolverStub) ListVisibleInboxAttentionTaskIDs(
	_ context.Context, _, _ string, taskIDs []string,
) (map[string]struct{}, error) {
	visible := make(map[string]struct{})
	for _, id := range taskIDs {
		if _, ok := s.visible[id]; ok {
			visible[id] = struct{}{}
		}
	}
	return visible, s.visibleErr
}

func (s prResolverStub) ResolveInboxAttentionItem(context.Context, string, string) (string, bool, error) {
	return s.revision, s.available, nil
}

func TestHideItemSnoozesPullRequestAtCurrentRevision(t *testing.T) {
	store := &sidecarStub{}
	service := NewService(&readerStub{}, store)
	service.SetPRItemResolver(prResolverStub{revision: "head-and-reasons", available: true})
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	err := service.HideItem(context.Background(), "user", "workspace", string(models.InboxItemKindPullRequest),
		"task", "head-and-reasons", string(models.InboxItemSidecarSnoozed), "1h", now)
	if err != nil {
		t.Fatalf("HideItem pull request: %v", err)
	}
	if len(store.entries) != 1 || store.entries[0].Revision != "head-and-reasons" || store.entries[0].SnoozeUntil == nil {
		t.Fatalf("sidecars = %+v, want current pull request revision and snooze", store.entries)
	}
}
