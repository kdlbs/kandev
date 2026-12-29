package securityutil

import "testing"

// @covers AC-PLATFORM-GIT-DIFF-FILE-METADATA-001.14
func TestIsKnownSafeGitFlagAllowsIgnoreSubmodulesNone(t *testing.T) {
	if !IsKnownSafeGitFlag("--ignore-submodules=none") {
		t.Fatal("the gitlink visibility comparison flag must be allowed")
	}
}

// @covers AC-PLATFORM-GIT-DIFF-FILE-METADATA-001.14
func TestIsKnownSafeGitFlagAllowsIgnoreSubmodulesDirty(t *testing.T) {
	if !IsKnownSafeGitFlag("--ignore-submodules=dirty") {
		t.Fatal("the pointer-only cumulative comparison flag must be allowed")
	}
}

func TestIsKnownSafeGitFlagRejectsIgnoreSubmodulesVariants(t *testing.T) {
	for _, flag := range []string{
		"--ignore-submodules", "--ignore-submodule", "--ignore-submod", "--ignore-submodules=",
		"--ignore-submodules=all", "--ignore-submodules=untracked",
		"--ignore-submodules=other", "--ignore-submodules=none-extra", "--ignore-submodules=none=all",
		" --ignore-submodules=none", "--ignore-submodules=none ", "--ignore-submodules=none\t",
		"--ignore-submodules=none\n", "--ignore-submodules=none\x00",
		"--ignore-submodules=dirty-extra", "--ignore-submodules=dirty=none",
		" --ignore-submodules=dirty", "--ignore-submodules=dirty ", "--ignore-submodules=dirty\t",
		"--ignore-submodules=dirty\n", "--ignore-submodules=dirty\x00",
	} {
		if IsKnownSafeGitFlag(flag) {
			t.Errorf("unsupported gitlink visibility flag %q admitted", flag)
		}
	}
}

// @covers AC-PLATFORM-GIT-DIFF-FILE-METADATA-001.12
func TestIsKnownSafeGitFlagAllowsSubmoduleShort(t *testing.T) {
	if !IsKnownSafeGitFlag("--submodule=short") {
		t.Fatal("the short gitlink comparison flag must be allowed")
	}
}

func TestIsKnownSafeGitFlagRejectsSubmoduleVariants(t *testing.T) {
	for _, flag := range []string{
		"--submodule", "--submod", "--submodule=", "--submodule=log", "--submodule=diff",
		"--submodule=other", "--submodule=short-extra", "--submodules=short",
		" --submodule=short", "--submodule=short ", "--submodule=short\t", "--submodule=short\n",
	} {
		if IsKnownSafeGitFlag(flag) {
			t.Errorf("unsupported submodule flag %q admitted", flag)
		}
	}
}

// @covers AC-PLATFORM-WORKSPACE-GIT-STATUS-001.47
func TestIsKnownSafeGitFlagDiscardStatus(t *testing.T) {
	for _, flag := range []string{"-z", "--untracked-files=no"} {
		if !IsKnownSafeGitFlag(flag) {
			t.Errorf("required Discard status flag %q rejected", flag)
		}
	}
	for _, flag := range []string{"-zz", "--untracked-files=all", "--untracked-files=no-extra"} {
		if IsKnownSafeGitFlag(flag) {
			t.Errorf("unsupported Discard status variant %q admitted", flag)
		}
	}
}

// @covers AC-PLATFORM-GIT-DIFF-FILE-METADATA-001.10
func TestIsKnownSafeGitFlagAllowsNoTextconv(t *testing.T) {
	if !IsKnownSafeGitFlag("--no-textconv") {
		t.Fatal("the actual-byte comparison flag must be allowed")
	}
}

func TestIsKnownSafeGitFlagRejectsNoTextconvVariants(t *testing.T) {
	for _, flag := range []string{
		"--no-textcon", "--no-textconv=true", "--no-textconv=", "--no-textconv-more",
		"--no-textconvs", "--no-textconv ", " --no-textconv", "--no-textconv\t",
	} {
		if IsKnownSafeGitFlag(flag) {
			t.Errorf("IsKnownSafeGitFlag(%q) = true, want false", flag)
		}
	}
}

// @covers AC-PLATFORM-GIT-DIFF-FILE-METADATA-001.8
func TestIsKnownSafeGitFlagAllowsNoExtDiff(t *testing.T) {
	if !IsKnownSafeGitFlag("--no-ext-diff") {
		t.Fatal("the built-in cumulative patch flag must be allowed")
	}
}

func TestIsKnownSafeGitFlagRejectsNoExtDiffVariants(t *testing.T) {
	for _, flag := range []string{"--no-ext-dif", "--no-ext-diff=true", "--no-ext-diff=", "--no-ext-diff-more", "--no-ext-diffs", "--no-ext-diff ", " --no-ext-diff"} {
		if IsKnownSafeGitFlag(flag) {
			t.Errorf("IsKnownSafeGitFlag(%q) = true, want false", flag)
		}
	}
}

// @covers AC-PLATFORM-GIT-DIFF-FILE-METADATA-001.6
func TestIsKnownSafeGitFlagAllowsNoColor(t *testing.T) {
	if !IsKnownSafeGitFlag("--no-color") {
		t.Fatal("the plain comparison output flag must be allowed")
	}
}

func TestIsKnownSafeGitFlagRejectsNoColorVariants(t *testing.T) {
	for _, flag := range []string{"--no-col", "--no-color=always", "--no-color=never", "--no-color=", "--no-color-moved", "--no-colors", "--no-color "} {
		if IsKnownSafeGitFlag(flag) {
			t.Errorf("IsKnownSafeGitFlag(%q) = true, want false", flag)
		}
	}
}

// TestIsKnownSafeGitFlagAllowsDiffPrefixFlags pins the output-formatting flags
// GetCumulativeDiff and ShowCommit pass to force stable a/ and b/ path
// prefixes regardless of a user's diff.noprefix config. They only affect diff
// header formatting (never repository mutation), so any value form is safe.
func TestIsKnownSafeGitFlagAllowsDiffPrefixFlags(t *testing.T) {
	for _, flag := range []string{"--src-prefix=a/", "--dst-prefix=b/", "--src-prefix=old/", "--dst-prefix=new/"} {
		if !IsKnownSafeGitFlag(flag) {
			t.Fatalf("IsKnownSafeGitFlag(%q) = false, want true — the cumulative-diff parser needs it", flag)
		}
	}
}

func TestIsValidBaseBranchRef(t *testing.T) {
	cases := map[string]bool{
		"main":              true,
		"release/v2":        true,
		"feature/foo-bar":   true,
		"origin/main":       true,
		"origin/release/v2": true,
		"":                  false,
		"main/":             false, // trailing slash
		"origin/main/":      false, // trailing slash after origin strip
		"a//b":              false, // consecutive slashes
		"bad..ref":          false, // path traversal
		"feature.lock":      false, // .lock suffix
		"bad branch":        false, // space
		"bad;rm -rf":        false, // shell metacharacters
		"-flag":             false, // leading dash (regex requires alphanumeric first)
		"/leading":          false, // leading slash
	}
	for ref, want := range cases {
		if got := IsValidBaseBranchRef(ref); got != want {
			t.Errorf("IsValidBaseBranchRef(%q) = %v, want %v", ref, got, want)
		}
	}
}

func TestIsValidDefaultBranchName(t *testing.T) {
	cases := map[string]bool{
		"main":            true,
		"release/v2":      true,
		"feature/foo-bar": true,
		"":                false,
		"main/":           false, // trailing slash, via IsValidBaseBranchRef
		"a//b":            false, // consecutive slashes, via IsValidBaseBranchRef
		"HEAD":            false, // git symbolic ref
		"ORIG_HEAD":       false, // git symbolic ref
		"FETCH_HEAD":      false, // git symbolic ref
		"MERGE_HEAD":      false, // git symbolic ref
		"head":            true,  // lowercase is a real, distinct ref name
	}
	for branch, want := range cases {
		if got := IsValidDefaultBranchName(branch); got != want {
			t.Errorf("IsValidDefaultBranchName(%q) = %v, want %v", branch, got, want)
		}
	}
}

func TestIsGitSymbolicRef(t *testing.T) {
	for _, ref := range []string{"HEAD", "ORIG_HEAD", "FETCH_HEAD", "MERGE_HEAD"} {
		if !IsGitSymbolicRef(ref) {
			t.Errorf("IsGitSymbolicRef(%q) = false, want true", ref)
		}
	}
	for _, ref := range []string{"main", "head", "MERGE_HEAD_2"} {
		if IsGitSymbolicRef(ref) {
			t.Errorf("IsGitSymbolicRef(%q) = true, want false", ref)
		}
	}
}

func TestIsKnownSafeGitFlagAllowsRequiredGitOperationFlags(t *testing.T) {
	for _, flag := range []string{"--dry-run", "--first-parent", "--is-ancestor"} {
		if !IsKnownSafeGitFlag(flag) {
			t.Fatalf("%s must be allowed for the git operations that use it", flag)
		}
	}
}

func TestIsKnownSafeGitFlagAllowsTurnCheckpointCommands(t *testing.T) {
	for _, flag := range []string{
		"--absolute-git-dir", "--show-object-format", "--raw", "--no-abbrev", "--numstat",
		"--binary", "--ignore-all-space",
		"--bool", "--default=false", "--find-copies-harder", "--no-assume-unchanged",
		"--no-skip-worktree", "--renormalize", "--sparse", "--stdin", "--no-split-index",
		"-r", "-v", "-s", "-u", "-q",
	} {
		if !IsKnownSafeGitFlag(flag) {
			t.Errorf("turn checkpoint flag %q rejected", flag)
		}
	}
	for _, flag := range []string{"--sparse=true", "--show-object-format=storage", "--default=false-extra", "--no-split-index=true"} {
		if IsKnownSafeGitFlag(flag) {
			t.Errorf("unsafe turn checkpoint flag variant %q accepted", flag)
		}
	}
}

func TestIsKnownSafeGitFlagRejectsPushOptionPrefixes(t *testing.T) {
	for _, flag := range []string{"--push", "--push-option=notify"} {
		if IsKnownSafeGitFlag(flag) {
			t.Fatalf("IsKnownSafeGitFlag(%q) = true, want false", flag)
		}
	}
}

// TestIsKnownSafeGitFlagAllowsRebaseAndAbort pins the two flags the git-pull
// rebase path needs. GitOperator.Pull builds "pull --rebase <remote> <branch>"
// and, when the rebase conflicts, recovers with "rebase --abort"; both were
// rejected here, so POST /api/v1/git/pull {"rebase":true} could never succeed
// and POST /api/v1/git/abort never worked at all.
func TestIsKnownSafeGitFlagAllowsRebaseAndAbort(t *testing.T) {
	for _, flag := range []string{"--rebase", "--abort"} {
		if !IsKnownSafeGitFlag(flag) {
			t.Fatalf("IsKnownSafeGitFlag(%q) = false, want true — the git pull --rebase path needs it", flag)
		}
	}
}

// TestIsKnownSafeGitFlagRejectsRebaseAndAbortVariants pins that --rebase and
// --abort are allowed as exact arguments only. The bulk of the allowlist
// matches by prefix, which for these two would also admit "--rebase-merges",
// "--rebase=interactive" (spawns an editor), and "--abort-on-*", none of which
// this codebase issues.
func TestIsKnownSafeGitFlagRejectsRebaseAndAbortVariants(t *testing.T) {
	for _, flag := range []string{
		"--rebase-merges",
		"--rebase=interactive",
		"--rebase=i",
		"--abort-on-error",
		"--aborted",
	} {
		if IsKnownSafeGitFlag(flag) {
			t.Fatalf("IsKnownSafeGitFlag(%q) = true, want false — only the exact flags are allowed", flag)
		}
	}
}

func TestIsValidExpectedBranchName(t *testing.T) {
	for _, tc := range []struct {
		branch string
		want   bool
	}{
		{branch: "main", want: true},
		{branch: "feature/work", want: true},
		{branch: "release/v1.2.3", want: true},
		{branch: "", want: false},
		{branch: "HEAD", want: false},
		{branch: "ORIG_HEAD", want: false},
		{branch: "FETCH_HEAD", want: false},
		{branch: "MERGE_HEAD", want: false},
		{branch: "main/", want: false},
		{branch: "a//b", want: false},
		{branch: "a..b", want: false},
		{branch: "main.lock", want: false},
		{branch: "-flag", want: false},
		{branch: "has space", want: false},
		// A local branch may legally carry this name, and it is validated as
		// itself rather than as the "main" IsValidBaseBranchRef would strip to.
		{branch: "origin/main", want: true},
		// Distinguishes this validator from IsValidBaseBranchRef, which strips
		// the prefix and then rejects the leading dash of the remainder.
		{branch: "origin/-dash", want: true},
	} {
		t.Run(tc.branch, func(t *testing.T) {
			if got := IsValidExpectedBranchName(tc.branch); got != tc.want {
				t.Errorf("IsValidExpectedBranchName(%q) = %v, want %v", tc.branch, got, tc.want)
			}
		})
	}
}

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
