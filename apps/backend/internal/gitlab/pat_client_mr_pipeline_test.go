package gitlab

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
)

func TestPATClient_GetMRStatus_UsesMergeRequestPipeline(t *testing.T) {
	cases := map[string]struct {
		ref, sha, parent string
		want             bool
		branchPipeline   bool
	}{
		"merge request pipeline":                {ref: "refs/merge-requests/1/head", sha: "abc123", want: true},
		"merged results pipeline":               {ref: "refs/merge-requests/1/merge", sha: "merged", parent: "abc123", want: true},
		"merged results over a branch pipeline": {ref: "refs/merge-requests/1/merge", sha: "merged", parent: "abc123", want: true, branchPipeline: true},
		"merged results of old head":            {ref: "refs/merge-requests/1/merge", sha: "merged", parent: "old", want: false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			host, stop := newTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body any
				switch r.URL.Path {
				case "/projects/g/p/merge_requests/1":
					body = map[string]any{
						"iid": 1, "project_id": 7, "state": "opened", "source_branch": "feature", "sha": "abc123",
						"head_pipeline": map[string]any{
							"id": 99, "project_id": 7, "status": "success", "ref": tc.ref, "sha": tc.sha,
						},
					}
				case "/projects/g/p/merge_requests/1/approvals":
					body = map[string]any{"approved_by": []any{}, "approvals_required": 0}
				case "/projects/g/p/pipelines":
					body = []any{}
					if tc.branchPipeline {
						body = []map[string]any{{"id": 50, "status": "success", "ref": "feature", "sha": "abc123"}}
					}
				case "/projects/g/p/pipelines/50/jobs":
					body = []map[string]any{{"id": 2, "name": "lint", "status": "success"}}
				case "/projects/g/p/repository/commits/merged":
					body = map[string]any{"parent_ids": []string{"target-tip", tc.parent}}
				case "/projects/g/p/pipelines/99/jobs":
					body = []map[string]any{{"id": 1, "name": "build", "status": "success"}}
				default:
					t.Errorf("unexpected path %q", r.URL.Path)
				}
				_ = json.NewEncoder(w).Encode(body)
			}))
			t.Cleanup(stop)

			status, err := NewPATClient(host, "tok").GetMRStatus(context.Background(), "g/p", 1)
			if err != nil {
				t.Fatalf("GetMRStatus() error = %v", err)
			}
			got := status.LatestPipeline != nil && len(status.LatestPipeline.Jobs) == 1 && status.LatestPipeline.ID == 99
			if got != tc.want {
				t.Fatalf("pipeline used = %v, want %v", got, tc.want)
			}
		})
	}
}
