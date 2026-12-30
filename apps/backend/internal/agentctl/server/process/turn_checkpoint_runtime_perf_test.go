//go:build runtimeperf

package process

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/common/logger"
)

var checkpointFieldsSink int
var checkpointPathSink bool

func TestTurnCheckpointIndexReuseDiscovery(t *testing.T) {
	const count = 1000
	root := gitBenchmarkFixture(t, count)
	fileDir := filepath.Join(root, "src", "dir")
	if err := os.MkdirAll(fileDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < count; i++ {
		if err := os.WriteFile(filepath.Join(fileDir, fmt.Sprintf("file-%06d.go", i)), []byte("fixture"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gitBenchmarkCommand(t, root, nil, "add", "-A")
	t.Run("unflagged", func(t *testing.T) { compareCheckpointIndexReuse(t, root) })
	gitBenchmarkCommand(t, root, nil, "update-index", "--assume-unchanged", "src/dir/file-000000.go")
	t.Run("assume-unchanged", func(t *testing.T) { compareCheckpointIndexReuse(t, root) })
	gitBenchmarkCommand(t, root, nil, "update-index", "--no-assume-unchanged", "--skip-worktree", "src/dir/file-000000.go")
	t.Run("skip-worktree", func(t *testing.T) { compareCheckpointIndexReuse(t, root) })
}

func compareCheckpointIndexReuse(t *testing.T, root string) {
	t.Helper()
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "console"})
	if err != nil {
		t.Fatal(err)
	}
	operator := NewGitOperator(root, log, nil)
	operator.setEnvironmentProvider(func() []string { return hermeticTestGitEnv(os.Environ()) })
	privateDir := t.TempDir()
	var deltas []float64
	for pair := 0; pair < 10; pair++ {
		var elapsed [2]time.Duration
		var trees [2]string
		for step := 0; step < 2; step++ {
			variant := step
			if pair%2 == 1 {
				variant = 1 - step
			}
			indexPath := filepath.Join(privateDir, fmt.Sprintf("index-%d-%d", pair, variant))
			present, err := copyTurnCheckpointIndex(filepath.Join(root, ".git", "index"), indexPath)
			if err != nil || !present {
				t.Fatalf("copy index: present=%v err=%v", present, err)
			}
			started := time.Now()
			if variant == 0 {
				err = prepareTurnCheckpointIndexBaseline(t.Context(), operator, indexPath)
			} else {
				err = operator.prepareTurnCheckpointIndex(t.Context(), indexPath, true, false)
			}
			elapsed[variant] = time.Since(started)
			if err != nil {
				t.Fatal(err)
			}
			tree, err := operator.turnCheckpointOutput(t.Context(), indexPath, "write-tree")
			if err != nil {
				t.Fatal(err)
			}
			trees[variant] = string(tree)
			if err := os.Remove(indexPath); err != nil {
				t.Fatal(err)
			}
		}
		if trees[0] != trees[1] {
			t.Fatal("baseline and candidate produced different trees")
		}
		deltas = append(deltas, float64(elapsed[1])/float64(elapsed[0])-1)
	}
	sort.Float64s(deltas)
	t.Logf("private index preparation paired median change: %.2f%% (10 pairs, no acceptance verdict)", 50*(deltas[4]+deltas[5]))
}

func prepareTurnCheckpointIndexBaseline(ctx context.Context, operator *GitOperator, indexPath string) error {
	if _, err := operator.turnCheckpointOutput(ctx, indexPath, "update-index", "--no-split-index"); err != nil {
		return err
	}
	sparse, err := operator.turnCheckpointSparseMode(ctx)
	if err != nil {
		return err
	}
	if err := operator.refreshTurnCheckpointIndexFlagsLegacy(ctx, indexPath); err != nil {
		return err
	}
	return operator.stageTurnCheckpointIndex(ctx, indexPath, sparse, nil, false)
}

func BenchmarkTurnCheckpointPathValidation(b *testing.B) {
	root := b.TempDir()
	input := []byte("src/components/some-file.go")
	b.Run("baseline", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			checkpointPathSink = previousSafeTurnCheckpointPath(root, input)
		}
	})
	b.Run("candidate", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			checkpointPathSink = safeTurnCheckpointPath(root, input)
		}
	})
	parent := []byte("src/../file.go")
	b.Run("baseline-parent", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			checkpointPathSink = previousSafeTurnCheckpointPath(root, parent)
		}
	})
	b.Run("candidate-parent", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			checkpointPathSink = safeTurnCheckpointPath(root, parent)
		}
	})
}

func BenchmarkTurnCheckpointMetadataFields(b *testing.B) {
	input := []byte("100644 1234567890123456789012345678901234567890 0")
	b.Run("baseline", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			fields := strings.Fields(string(input))
			checkpointFieldsSink = len(fields[0])
		}
	})
	b.Run("candidate", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			fields, ok := turnCheckpointMetadataFields(input)
			if !ok {
				b.Fatal("invalid fixture")
			}
			checkpointFieldsSink = len(fields[0])
		}
	})
}

func BenchmarkTurnCheckpointCandidateRecordScan(b *testing.B) {
	input := bytes.Repeat([]byte("src/example/checkpoint.go\x00"), 10000)
	b.Run("baseline", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			paths := bytes.Split(input[:len(input)-1], []byte{0})
			total := 0
			for _, path := range paths {
				total += len(path)
			}
			checkpointFieldsSink = total
		}
	})
	b.Run("candidate", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			count := bytes.Count(input, []byte{0})
			total := 0
			for remaining := input; len(remaining) > 0; {
				path, rest, _ := bytes.Cut(remaining, []byte{0})
				remaining = rest
				total += len(path)
			}
			checkpointFieldsSink = total + count - 10000
		}
	})
}

func BenchmarkTurnCheckpointFlagScan(b *testing.B) {
	root := b.TempDir()
	input := bytes.Repeat([]byte("H src/components/file.go\x00"), 10000)
	b.Run("baseline", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			for _, entry := range bytes.Split(input[:len(input)-1], []byte{0}) {
				if _, _, _, err := turnCheckpointIndexFlagAction(entry, root); err != nil {
					b.Fatal(err)
				}
			}
		}
	})
	b.Run("candidate", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if _, _, err := turnCheckpointFlaggedPaths(context.Background(), input, root); err != nil {
				b.Fatal(err)
			}
		}
	})
}
