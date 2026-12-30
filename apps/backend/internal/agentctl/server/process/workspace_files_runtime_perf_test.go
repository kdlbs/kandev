//go:build runtimeperf

package process

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentctl/types"
)

var workspaceFilesBenchmarkSink types.FileListUpdate

func BenchmarkWorkspaceFileListEmptyExclusions(b *testing.B) {
	for _, count := range []int{1000, 42000} {
		files := make([]types.FileEntry, count)
		for i := range files {
			files[i].Path = fmt.Sprintf("src/directory/file-%06d.go", i)
		}
		update := types.FileListUpdate{Files: files}
		b.Run(fmt.Sprintf("%d/baseline", count), func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				result := update
				result.Files = make([]types.FileEntry, 0, len(update.Files))
				result.Files = append(result.Files, update.Files...)
				workspaceFilesBenchmarkSink = result
			}
		})
		b.Run(fmt.Sprintf("%d/candidate", count), func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				workspaceFilesBenchmarkSink = filterFileList(update, nil)
			}
		})
	}
}

// BenchmarkWorkspaceGitListing parses an actual isolated Git index listing.
// It is supplementary to the full refresh/search and foreground protocol.
func BenchmarkWorkspaceGitListing(b *testing.B) {
	for _, count := range []int{1000, 42000} {
		b.Run(fmt.Sprintf("%d", count), func(b *testing.B) {
			root := gitBenchmarkFixture(b, count)
			for _, variant := range []struct {
				name string
				fn   func([]byte) ([]types.FileEntry, error)
			}{{"baseline", benchmarkInventoryBaseline}, {"packed", packWorkspaceFileInventory}} {
				b.Run(variant.name, func(b *testing.B) {
					b.ReportAllocs()
					for i := 0; i < b.N; i++ {
						output := gitBenchmarkCommand(b, root, nil, "ls-files", "-v", "--stage", "-z")
						entries, err := variant.fn(output)
						if err != nil || len(entries) != count {
							b.Fatalf("inventory count %d, error %v", len(entries), err)
						}
						workspaceFilesBenchmarkSink = types.FileListUpdate{Files: entries}
					}
				})
			}
		})
	}
}

func gitBenchmarkFixture(t testing.TB, count int) string {
	t.Helper()
	root := t.TempDir()
	gitBenchmarkCommand(t, root, nil, "init", "--quiet")
	blob := strings.TrimSpace(string(gitBenchmarkCommand(t, root, []byte("fixture"), "hash-object", "-w", "--stdin")))
	var index bytes.Buffer
	for i := 0; i < count; i++ {
		fmt.Fprintf(&index, "100644 %s\tsrc/dir/file-%06d.go\x00", blob, i)
	}
	gitBenchmarkCommand(t, root, index.Bytes(), "update-index", "-z", "--index-info")
	return root
}

func gitBenchmarkCommand(b testing.TB, root string, input []byte, args ...string) []byte {
	b.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = root
	cmd.Env = hermeticTestGitEnv(os.Environ())
	if input != nil {
		cmd.Stdin = bytes.NewReader(input)
	}
	output, err := cmd.Output()
	if err != nil {
		b.Fatalf("git %v: %v", args, err)
	}
	return output
}

func TestWorkspaceGitListingDiscovery(t *testing.T) {
	for _, count := range []int{1000, 42000} {
		t.Run(fmt.Sprintf("%d", count), func(t *testing.T) {
			root := gitBenchmarkFixture(t, count)
			fixture := gitBenchmarkCommand(t, root, nil, "ls-files", "-v", "--stage", "-z")
			baseline, err := benchmarkInventoryBaseline(bytes.Clone(fixture))
			if err != nil {
				t.Fatal(err)
			}
			candidate, err := packWorkspaceFileInventory(bytes.Clone(fixture))
			if err != nil || len(candidate) != count || !reflect.DeepEqual(baseline, candidate) {
				t.Fatalf("inventory mismatch: count=%d error=%v", len(candidate), err)
			}
			var deltas []float64
			for pair := 0; pair < 10; pair++ {
				var elapsed [2]time.Duration
				for step := 0; step < 2; step++ {
					variant := step
					if pair%2 == 1 {
						variant = 1 - step
					}
					started := time.Now()
					output := gitBenchmarkCommand(t, root, nil, "ls-files", "-v", "--stage", "-z")
					var entries []types.FileEntry
					if variant == 0 {
						entries, err = benchmarkInventoryBaseline(output)
					} else {
						entries, err = packWorkspaceFileInventory(output)
					}
					elapsed[variant] = time.Since(started)
					if err != nil || len(entries) != count {
						t.Fatalf("inventory count %d, error %v", len(entries), err)
					}
				}
				deltas = append(deltas, float64(elapsed[1])/float64(elapsed[0])-1)
			}
			sort.Float64s(deltas)
			t.Logf("Git listing plus parse paired median change: %.2f%% (10 pairs, no acceptance verdict)", 50*(deltas[4]+deltas[5]))
		})
	}
}

func TestWorkspaceSearchDiscovery(t *testing.T) {
	for _, count := range []int{1000, 42000} {
		t.Run(fmt.Sprintf("%d", count), func(t *testing.T) {
			root := gitBenchmarkFixture(t, count)
			fixture := gitBenchmarkCommand(t, root, nil, "ls-files", "-v", "--stage", "-z")
			baseline, err := benchmarkInventoryBaseline(bytes.Clone(fixture))
			if err != nil {
				t.Fatal(err)
			}
			packed, err := packWorkspaceFileInventory(bytes.Clone(fixture))
			if err != nil || len(packed) != count || !reflect.DeepEqual(baseline, packed) {
				t.Fatalf("inventory mismatch: count=%d error=%v", len(packed), err)
			}
			trackers := []*WorkspaceTracker{
				{currentFiles: types.FileListUpdate{Files: baseline}},
				{currentFiles: types.FileListUpdate{Files: packed}},
			}
			want := trackers[0].SearchFiles("file-00042", 20)
			if len(want) == 0 {
				t.Fatal("search fixture produced no matches")
			}
			if got := trackers[1].SearchFiles("file-00042", 20); !reflect.DeepEqual(got, want) {
				t.Fatal("search results differ")
			}
			var deltas []float64
			for pair := 0; pair < 10; pair++ {
				var elapsed [2]time.Duration
				for step := 0; step < 2; step++ {
					variant := step
					if pair%2 == 1 {
						variant = 1 - step
					}
					started := time.Now()
					got := trackers[variant].SearchFiles("file-00042", 20)
					elapsed[variant] = time.Since(started)
					if !reflect.DeepEqual(got, want) {
						t.Fatal("search results changed")
					}
				}
				deltas = append(deltas, float64(elapsed[1])/float64(elapsed[0])-1)
			}
			sort.Float64s(deltas)
			t.Logf("in-process search paired median change: %.2f%%; sorted paired changes=%v (no acceptance verdict)", 50*(deltas[4]+deltas[5]), deltas)
		})
	}
}

func benchmarkInventoryBaseline(out []byte) ([]types.FileEntry, error) {
	entries := make([]types.FileEntry, 0)
	for _, record := range strings.Split(string(out), "\x00") {
		if record == "" {
			continue
		}
		path, gitlink, err := workspaceFileRecordPath(record)
		if err != nil {
			return nil, err
		}
		if gitlink || isRootOwnershipMarkerPath(path) {
			continue
		}
		entries = append(entries, types.FileEntry{Path: path})
	}
	return entries, nil
}

func BenchmarkWorkspaceInventoryPacking(b *testing.B) {
	for _, count := range []int{1000, 42000} {
		var fixture strings.Builder
		for i := 0; i < count; i++ {
			fmt.Fprintf(&fixture, "H 100644 1234567890123456789012345678901234567890 0\tsrc/dir/file-%06d.go\x00", i)
		}
		original := []byte(fixture.String())
		for _, variant := range []struct {
			name string
			fn   func([]byte) ([]types.FileEntry, error)
		}{{"baseline", benchmarkInventoryBaseline}, {"packed", packWorkspaceFileInventory}} {
			b.Run(fmt.Sprintf("%d/%s", count, variant.name), func(b *testing.B) {
				b.ReportAllocs()
				for i := 0; i < b.N; i++ {
					entries, err := variant.fn(bytes.Clone(original))
					if err != nil || len(entries) != count {
						b.Fatal("inventory mismatch", err)
					}
					workspaceFilesBenchmarkSink = types.FileListUpdate{Files: entries}
				}
			})
		}
	}
}
