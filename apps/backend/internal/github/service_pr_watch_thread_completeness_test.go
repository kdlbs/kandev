package github

import (
	"context"
	"testing"
)

func TestSyncTaskPRReviewThreadsRequireCompleteConnection(t *testing.T) {
	tests := []struct {
		name             string
		responses        func(*testing.T) []string
		wantPopulated    bool
		wantStoredThread int
	}{
		{
			name: "initial count exceeds nodes",
			responses: func(t *testing.T) []string {
				return []string{batchedPRReviewThreadsResponse(t, 1, []map[string]bool{}, false, "")}
			},
			wantStoredThread: 1,
		},
		{
			name: "null thread node",
			responses: func(t *testing.T) []string {
				return []string{batchedPRReviewThreadsResponse(t, 1, []map[string]bool{nil}, false, "")}
			},
			wantStoredThread: 1,
		},
		{
			name: "short final page",
			responses: func(t *testing.T) []string {
				return []string{
					batchedPRReviewThreadsResponse(t, 102, resolvedReviewThreadNodes(100), true, "cursor-1"),
					reviewThreadPageResponse(t, resolvedReviewThreadNodes(1), false, "cursor-2"),
				}
			},
			wantStoredThread: 1,
		},
		{
			name: "complete pages clear threads",
			responses: func(t *testing.T) []string {
				return []string{
					batchedPRReviewThreadsResponse(t, 102, resolvedReviewThreadNodes(100), true, "cursor-1"),
					reviewThreadPageResponse(t, resolvedReviewThreadNodes(2), false, "cursor-2"),
				}
			},
			wantPopulated:    true,
			wantStoredThread: 0,
		},
		{
			name: "complete empty connection clears threads",
			responses: func(t *testing.T) []string {
				return []string{batchedPRReviewThreadsResponse(t, 0, []map[string]bool{}, false, "")}
			},
			wantPopulated:    true,
			wantStoredThread: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service, store, _ := setupSyncTest(t)
			ctx := context.Background()
			row := reviewEvidenceTaskPR("thread-completeness")
			row.UnresolvedReviewThreads = 1
			if err := store.CreateTaskPR(ctx, row); err != nil {
				t.Fatal(err)
			}

			exec := &stubGraphQLExecutor{responses: tt.responses(t)}
			statuses, err := runBatchedPRQuery(ctx, exec, []graphQLPRRef{{Owner: "acme", Repo: "widget", Number: 42}})
			if err != nil {
				t.Fatalf("read PR status: %v", err)
			}
			status := statuses[prStatusCacheKey("acme", "widget", 42)]
			if status == nil {
				t.Fatal("missing PR status")
			}
			if status.UnresolvedReviewThreadsPopulated != tt.wantPopulated {
				t.Fatalf("thread evidence populated = %v, want %v", status.UnresolvedReviewThreadsPopulated, tt.wantPopulated)
			}
			if err := service.SyncTaskPR(ctx, row.TaskID, status); err != nil {
				t.Fatalf("sync PR status: %v", err)
			}
			stored, err := store.GetTaskPR(ctx, row.TaskID)
			if err != nil {
				t.Fatal(err)
			}
			if stored.UnresolvedReviewThreads != tt.wantStoredThread {
				t.Fatalf("stored unresolved threads = %d, want %d", stored.UnresolvedReviewThreads, tt.wantStoredThread)
			}
		})
	}
}
