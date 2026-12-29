package securityutil

import (
	"strings"
	"testing"
)

// TestUnicodeBranchNames covers AC-TASKS-REMOTE-CONTRIBUTION-TASKS-001.8.
func TestUnicodeBranchNames(t *testing.T) {
	for _, branch := range []string{"feature/로그인", "feature/हिन्दी", "feature/ที่", "feature/cafe\u0301"} {
		if !IsValidBranchName(branch) || !IsValidBaseBranchRef("origin/"+branch) {
			t.Errorf("rejected %q", branch)
		}
	}
	for _, branch := range []string{"\u0301bad", "\u115f", "\u1160", "\u3164", "\uffa0", "bad\xff", "has space", "a;bad", "-flag", "a..b", "a.lock", "x\u115f", "x\u1160", "x\u3164", "x\uffa0", "x\u034f", "x\ufe0f", "x\u202e"} {
		if IsValidBranchName(branch) {
			t.Errorf("accepted %q", branch)
		}
	}
	if !IsValidBranchName(strings.Repeat("a", 255)) || IsValidBranchName(strings.Repeat("a", 256)) {
		t.Error("branch byte limit incorrect")
	}

}
