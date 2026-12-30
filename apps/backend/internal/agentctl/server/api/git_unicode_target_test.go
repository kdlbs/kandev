package api

import (
	"encoding/json"
	"net/url"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/server/process"
)

func TestHandleGitLog_UnicodeTargetBranch(t *testing.T) {
	fixture := newGitAPIFixture(t)
	runGitAPI(t, fixture.repo, "branch", "release/हिन्दी", "HEAD~1")
	got := gitLogSubjects(t, fixture.server, "/api/v1/git/log?target_branch="+url.QueryEscape("release/हिन्दी"))
	if len(got) != 1 || got[0] != "feature two" {
		t.Fatalf("log = %v", got)
	}
}
func TestHandleGitCumulativeDiff_UnicodeTargetBranch(t *testing.T) {
	fixture := newGitAPIFixture(t)
	runGitAPI(t, fixture.repo, "branch", "release/हिन्दी", "HEAD~1")
	rec := getGitAPI(t, fixture.server, "/api/v1/git/cumulative-diff?base="+fixture.head(t)+"&target_branch="+url.QueryEscape("release/हिन्दी"))
	var result process.CumulativeDiffResult
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if !result.Success {
		t.Fatalf("diff failed: %+v", result)
	}
	if _, ok := result.Files["two.txt"]; !ok {
		t.Fatalf("missing two.txt: %v", mapKeys(result.Files))
	}
	if _, ok := result.Files["one.txt"]; ok {
		t.Fatalf("unexpected one.txt: %v", mapKeys(result.Files))
	}
}

func TestHandleGitLog_InvisibleTargetBranch(t *testing.T) {
	fixture := newGitAPIFixture(t)
	for _, r := range []rune{'\u115f', '\u1160', '\u3164', '\uffa0'} {
		name := "release/" + string(r)
		runGitAPI(t, fixture.repo, "branch", name, "HEAD~1")
		got := gitLogSubjects(t, fixture.server, "/api/v1/git/log?target_branch="+url.QueryEscape(name))
		if len(got) == 1 && got[0] == "feature two" {
			t.Fatalf("accepted invisible target %q: %v", name, got)
		}
	}
}
func TestHandleGitCumulativeDiff_InvisibleTargetBranch(t *testing.T) {
	fixture := newGitAPIFixture(t)
	for _, r := range []rune{'\u115f', '\u1160', '\u3164', '\uffa0'} {
		name := "release/" + string(r)
		runGitAPI(t, fixture.repo, "branch", name, "HEAD~1")
		rec := getGitAPI(t, fixture.server, "/api/v1/git/cumulative-diff?base="+fixture.head(t)+"&target_branch="+url.QueryEscape(name))
		var result process.CumulativeDiffResult
		if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		if !result.Success {
			t.Fatalf("diff failed: %+v", result)
		}
		if _, ok := result.Files["two.txt"]; ok {
			t.Fatalf("accepted invisible target %q: %v", name, mapKeys(result.Files))
		}
	}
}
