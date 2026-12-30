package process

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/common/turnchanges"
)

func TestTurnCheckpointStagedFlagsMatchGit(t *testing.T) {
	repo, cleanup := setupTestRepo(t)
	t.Cleanup(cleanup)
	for _, flag := range []string{"", "--assume-unchanged", "--skip-worktree"} {
		t.Run(flag, func(t *testing.T) {
			runGit(t, repo, "update-index", "--no-assume-unchanged", "--no-skip-worktree", "README.md")
			if flag != "" {
				runGit(t, repo, "update-index", flag, "README.md")
			}
			ordinary := []byte(runGit(t, repo, "ls-files", "-v", "-z"))
			staged := []byte(runGit(t, repo, "ls-files", "-v", "--stage", "-z"))
			wantAssume, wantSkip, err := turnCheckpointFlaggedPaths(context.Background(), ordinary, repo)
			if err != nil {
				t.Fatal(err)
			}
			gotAssume, gotSkip, err := turnCheckpointFlaggedStagedPaths(context.Background(), staged, repo)
			if err != nil || !bytes.Equal(gotAssume, wantAssume) || !bytes.Equal(gotSkip, wantSkip) {
				t.Fatalf("flag mismatch: assume=%q/%q skip=%q/%q err=%v", gotAssume, wantAssume, gotSkip, wantSkip, err)
			}
		})
	}
}

func TestTurnCheckpointIndexRecordBoundaries(t *testing.T) {
	root := t.TempDir()
	for _, tc := range []struct {
		name, flags, staged string
		wantError           bool
	}{
		{"empty", "", "", false},
		{"valid", "H tracked\x00", "H 100644 abc 0\ttracked\x00", false},
		{"unterminated", "H tracked", "H 100644 abc 0\ttracked", true},
		{"empty-record", "\x00", "\x00", true},
		{"trailing-empty-record", "H tracked\x00\x00", "H 100644 abc 0\ttracked\x00\x00", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, _, flagsErr := turnCheckpointFlaggedPaths(t.Context(), []byte(tc.flags), root)
			_, stagedErr := preserveMissingTurnCheckpointEntries(t.Context(), []byte(tc.staged), root)
			if (flagsErr != nil) != tc.wantError || (stagedErr != nil) != tc.wantError {
				t.Fatalf("flags error=%v staged error=%v, wantError=%v", flagsErr, stagedErr, tc.wantError)
			}
		})
	}
}

func TestTurnCheckpointAssumeFlagDoesNotChangePreservedEntries(t *testing.T) {
	root := t.TempDir()
	for _, record := range []string{"100644 abc 0\tmissing", "160000 abc 0\tmissing"} {
		for _, flags := range [][2]byte{{'h', 'H'}, {'s', 'S'}} {
			before, beforePreserved, beforeErr := missingTurnCheckpointIndexEntry(append([]byte{flags[0], ' '}, record...), root)
			after, afterPreserved, afterErr := missingTurnCheckpointIndexEntry(append([]byte{flags[1], ' '}, record...), root)
			if beforeErr != nil || afterErr != nil || beforePreserved != afterPreserved || !bytes.Equal(before, after) {
				t.Fatalf("record %q flags %q/%q: before=%q,%v,%v after=%q,%v,%v", record, flags[0], flags[1], before, beforePreserved, beforeErr, after, afterPreserved, afterErr)
			}
		}
	}
}

func TestTurnCheckpointStagedListingReuse(t *testing.T) {
	repo, cleanup := setupTestRepo(t)
	t.Cleanup(cleanup)
	originalIndex, err := os.ReadFile(filepath.Join(repo, ".git", "index"))
	if err != nil {
		t.Fatal(err)
	}
	privateIndex := filepath.Join(t.TempDir(), "index")
	if present, err := copyTurnCheckpointIndex(filepath.Join(repo, ".git", "index"), privateIndex); err != nil || !present {
		t.Fatalf("copy index: present=%v err=%v", present, err)
	}
	operator := NewGitOperator(repo, newTestLogger(t), nil)
	ctx := t.Context()
	listing, reusable, err := operator.refreshTurnCheckpointIndexFlags(ctx, privateIndex)
	if err != nil || !reusable {
		t.Fatalf("unchanged index: reusable=%v err=%v", reusable, err)
	}
	if err := operator.preflightTurnCheckpointBlobs(ctx, privateIndex); err != nil {
		t.Fatal(err)
	}
	after, err := operator.turnCheckpointOutput(ctx, privateIndex, "ls-files", "-v", "--stage", "-z")
	if err != nil || !bytes.Equal(listing, after) {
		t.Fatalf("preflight changed staged listing: err=%v", err)
	}
	cmd := exec.CommandContext(ctx, "git", "-C", repo, "update-index", "--assume-unchanged", "README.md")
	cmd.Env = append(hermeticTestGitEnv(os.Environ()), "GIT_INDEX_FILE="+privateIndex)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("flag private index: %v: %s", err, output)
	}
	if _, reusable, err := operator.refreshTurnCheckpointIndexFlags(ctx, privateIndex); err != nil || !reusable {
		t.Fatalf("assume-unchanged flag: reusable=%v err=%v", reusable, err)
	}
	cmd = exec.CommandContext(ctx, "git", "-C", repo, "update-index", "--skip-worktree", "README.md")
	cmd.Env = append(hermeticTestGitEnv(os.Environ()), "GIT_INDEX_FILE="+privateIndex)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("skip private index: %v: %s", err, output)
	}
	if _, reusable, err := operator.refreshTurnCheckpointIndexFlags(ctx, privateIndex); err != nil || reusable {
		t.Fatalf("skip-worktree flag: reusable=%v err=%v", reusable, err)
	}
	currentIndex, err := os.ReadFile(filepath.Join(repo, ".git", "index"))
	if err != nil || !bytes.Equal(originalIndex, currentIndex) {
		t.Fatalf("user index changed: %v", err)
	}
}

func previousSafeTurnCheckpointPath(workDir string, path []byte) bool {
	if len(path) == 0 {
		return false
	}
	value := string(path)
	if filepath.IsAbs(value) || filepath.IsAbs(filepath.FromSlash(value)) {
		return false
	}
	candidate := filepath.Join(workDir, filepath.FromSlash(value))
	relative, err := filepath.Rel(workDir, candidate)
	if err != nil || filepath.IsAbs(relative) || relative == ".." {
		return false
	}
	return !strings.HasPrefix(relative, ".."+string(os.PathSeparator))
}

func TestTurnCheckpointPathParity(t *testing.T) {
	root := t.TempDir()
	paths := []string{"", ".", "..", "../outside", "a/../inside", "a/../../outside", "./a//b", "a/..", ".../file", `a\b`, `..\b`, "\x00", string([]byte{'a', 0xff, 'b'}), filepath.Join(root, "absolute")}
	paths = append(paths, "../"+filepath.Base(root)+"/reentered")
	for _, workDir := range []string{root, filepath.Join(root, "."), root + string(os.PathSeparator), ".", ""} {
		for _, path := range paths {
			want := previousSafeTurnCheckpointPath(workDir, []byte(path))
			if got := safeTurnCheckpointPath(workDir, []byte(path)); got != want {
				t.Errorf("workDir=%q path=%q: got %v, want %v", workDir, path, got, want)
			}
		}
	}
}

func TestTurnCheckpointPathParityGenerated(t *testing.T) {
	root := t.TempDir()
	values := []byte{'a', 'b', '.', '/', '\\', 0, 0xff}
	random := rand.New(rand.NewSource(42))
	for i := 0; i < 10000; i++ {
		path := make([]byte, random.Intn(32))
		for j := range path {
			path[j] = values[random.Intn(len(values))]
		}
		if got, want := safeTurnCheckpointPath(root, path), previousSafeTurnCheckpointPath(root, path); got != want {
			t.Fatalf("path=%q: got %v, want %v", path, got, want)
		}
	}
}

func TestTurnCheckpointIndexMetadataFields(t *testing.T) {
	for _, input := range []string{"100644 abc 0", "  100644   abc  0 ", "160000\u00a0abc\u20030", "only two", "one two three four", "x\xff y z", "", "one\ttwo\nthree"} {
		got, ok := turnCheckpointMetadataFields([]byte(input))
		want := strings.Fields(input)
		if ok != (len(want) == 3) {
			t.Fatalf("%q: valid=%v, fields=%q", input, ok, want)
		}
		if ok {
			for i := range got {
				if string(got[i]) != want[i] {
					t.Fatalf("%q: field %d = %q, want %q", input, i, got[i], want[i])
				}
			}
		}
	}
}

func TestTurnCheckpointCandidatePathRecords(t *testing.T) {
	root := t.TempDir()
	for _, tc := range []struct {
		name, input string
		want        turnchanges.ReasonCode
	}{
		{"empty", "", ""},
		{"missing entry is ignored", "missing\x00", ""},
		{"unterminated", "missing", turnchanges.ReasonCaptureFailed},
		{"empty trailing record", "missing\x00\x00", turnchanges.ReasonUnsafeGitState},
		{"outside", "../outside\x00", turnchanges.ReasonUnsafeGitState},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := validateTurnCheckpointCandidateBytes([]byte(tc.input), root, 10)
			if tc.want == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			var checkpointErr *TurnCheckpointError
			if !errors.As(err, &checkpointErr) || checkpointErr.Reason != tc.want {
				t.Fatalf("got %v, want reason %s", err, tc.want)
			}
		})
	}
}

func TestTurnCheckpointPathContainment(t *testing.T) {
	root := t.TempDir()
	cases := []struct {
		path string
		want bool
	}{
		{"", false}, {"..", false}, {"../outside", false},
		{"a/../../outside", false}, {"a/../inside", true}, {"safe/file", true},
		{string([]byte{'a', 0xff, 'b'}), true},
		{filepath.Join(root, "absolute"), false},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprintf("%q", tc.path), func(t *testing.T) {
			if got := safeTurnCheckpointPath(root, []byte(tc.path)); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}
