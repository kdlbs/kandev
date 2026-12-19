package github

import (
	"net/http"
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

// @covers AC-INTEGRATIONS-GITHUB-PR-STATS-001.1, .2, .4
func TestController_GetStats_Range(t *testing.T) {
	router, store := setupControllerStoreTest(t)
	if _, err := store.db.Exec(`INSERT INTO workspaces (id) VALUES ('ws-2');
 INSERT INTO tasks (id, workspace_id) VALUES ('a','ws-1'),('b','ws-2')`); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(24 * time.Hour)
	recent, middle, old := now.AddDate(0, 0, -2), now.AddDate(0, 0, -14), now.AddDate(0, 0, -45)
	for i, pr := range []TaskPR{
		{TaskID: "a", WorkspaceID: "ws-1", CreatedAt: recent, CommentCount: 2, ChecksState: "success", ReviewState: "approved"},
		{TaskID: "a", WorkspaceID: "ws-1", CreatedAt: middle, CommentCount: 3, ChecksState: "failure", ReviewState: "changes_requested"},
		{TaskID: "a", WorkspaceID: "ws-1", CreatedAt: old, CommentCount: 7},
		{TaskID: "b", WorkspaceID: "ws-2", CreatedAt: recent, CommentCount: 99},
	} {
		pr.Owner, pr.Repo, pr.PRNumber = "owner", "repo", i+1
		merged := pr.CreatedAt.Add(time.Duration(i+1) * 3 * time.Hour)
		pr.MergedAt = &merged
		if err := store.CreateTaskPR(t.Context(), &pr); err != nil {
			t.Fatal(err)
		}
	}
	days := []DailyCount{{old.Format(time.DateOnly), 1}, {middle.Format(time.DateOnly), 1}, {recent.Format(time.DateOnly), 1}}
	for _, tc := range []struct {
		query                       string
		created, reviewed, comments int
		pass, approval, hours       float64
		daily                       []DailyCount
	}{
		{"&range=week", 1, 1, 2, 1, 1, 3, days[2:]},
		{"&range=month", 2, 2, 5, 0.5, 0.5, 4.5, days[1:]},
		{"&range=all", 3, 2, 12, 0.5, 0.5, 6, days},
		{"", 3, 2, 12, 0.5, 0.5, 6, days},
		{"&range=week&start_date=" + days[1].Date + "&end_date=" + days[1].Date, 1, 1, 3, 0, 0, 6, days[1:2]},
	} {
		t.Run(tc.query, func(t *testing.T) {
			response := doControllerRequest(router, http.MethodGet, "/api/v1/github/stats?workspace_id=ws-1"+tc.query)
			if response.Code != http.StatusOK {
				t.Fatalf("status %d: %s", response.Code, response.Body)
			}
			var got PRStats
			decodeControllerBody(t, response, &got)
			if got.TotalPRsCreated != tc.created || got.TotalPRsReviewed != tc.reviewed || got.TotalComments != tc.comments ||
				got.CIPassRate != tc.pass || got.ApprovalRate != tc.approval || got.AvgTimeToMergeHours != tc.hours ||
				!slices.Equal(got.PRsByDay, tc.daily) {
				t.Errorf("got %+v, want %+v", got, tc)
			}
		})
	}
}

// @covers AC-INTEGRATIONS-GITHUB-PR-STATS-001.1
func TestController_GetStats_InclusiveCutoff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		router, store := setupControllerStoreTest(t)
		if _, err := store.db.Exec("INSERT INTO tasks (id, workspace_id) VALUES ('a','ws-1')"); err != nil {
			t.Fatal(err)
		}
		time.Sleep(12 * time.Hour) // Advance the virtual clock past midnight.
		start := time.Now().UTC().AddDate(0, 0, -7)
		for i, created := range []time.Time{start.Add(-time.Second), start} {
			pr := &TaskPR{TaskID: "a", WorkspaceID: "ws-1", Owner: "owner", Repo: "repo", PRNumber: i + 1, CreatedAt: created}
			if err := store.CreateTaskPR(t.Context(), pr); err != nil {
				t.Fatal(err)
			}
		}
		response := doControllerRequest(router, http.MethodGet, "/api/v1/github/stats?workspace_id=ws-1&range=week")
		var got PRStats
		decodeControllerBody(t, response, &got)
		if got.TotalPRsCreated != 1 {
			t.Errorf("got %d records, want only the record at the cutoff", got.TotalPRsCreated)
		}
	})
}
