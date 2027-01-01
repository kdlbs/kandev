package filescan

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestMeasureUsesBoundedConcurrentPartitionsAndIndexedResults(t *testing.T) {
	root := t.TempDir()
	for index, contents := range []string{"one", "two", "three", "four", "five"} {
		partition := filepath.Join(root, string(rune('a'+index)))
		if err := os.Mkdir(partition, 0o700); err != nil {
			t.Fatalf("Mkdir(%s): %v", partition, err)
		}
		if err := os.WriteFile(filepath.Join(partition, "data"), []byte(contents), 0o600); err != nil {
			t.Fatalf("WriteFile(%s): %v", partition, err)
		}
	}

	var active atomic.Int32
	var maxActive atomic.Int32
	var started atomic.Int32
	release := make(chan struct{})
	var releaseOnce atomic.Bool
	progress := func(event Progress) {
		if event.Phase == PartitionStarted {
			current := active.Add(1)
			for {
				previous := maxActive.Load()
				if current <= previous || maxActive.CompareAndSwap(previous, current) {
					break
				}
			}
			if started.Add(1) == 2 && releaseOnce.CompareAndSwap(false, true) {
				close(release)
			}
			<-release
		}
		if event.Phase == PartitionCompleted {
			active.Add(-1)
		}
	}

	results := NewLimiter(2).Measure(context.Background(), []Root{{Path: root}}, progress)
	if len(results) != 1 {
		t.Fatalf("result count = %d, want one root result", len(results))
	}
	if results[0].Err != nil {
		t.Fatalf("root measurement error = %v", results[0].Err)
	}
	if results[0].Bytes != int64(len("one"+"two"+"three"+"four"+"five")) {
		t.Fatalf("root bytes = %d, want all partition bytes", results[0].Bytes)
	}
	if maxActive.Load() != 2 {
		t.Fatalf("max active partitions = %d, want limiter ceiling 2", maxActive.Load())
	}
}

func TestMeasurePreservesRootOptionsAndProgressOrder(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "included"), []byte("included"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "excluded"), []byte("excluded"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "included"), filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}

	var events []Progress
	results := NewLimiter(1).Measure(context.Background(), []Root{{
		Path:          root,
		SymlinkPolicy: SkipSymlinks,
		Exclude: func(path string, _ os.DirEntry) bool {
			return filepath.Base(path) == "excluded"
		},
	}}, func(event Progress) {
		events = append(events, event)
	})
	if len(results) != 1 {
		t.Fatalf("result count = %d, want one root result", len(results))
	}
	if results[0].Err != nil {
		t.Fatalf("root measurement error = %v", results[0].Err)
	}
	if results[0].Bytes != int64(len("included")) {
		t.Fatalf("root bytes = %d, want included file only", results[0].Bytes)
	}
	if len(events) == 0 || events[len(events)-1].Phase != RootCompleted {
		t.Fatalf("last progress event = %#v, want root completion", events)
	}
	if events[len(events)-1].CompletedRoots != 1 || events[len(events)-1].TotalRoots != 1 {
		t.Fatalf("root progress = %#v, want 1/1", events[len(events)-1])
	}
}

func TestMeasureReportsOverlappedBytesPerFile(t *testing.T) {
	root := t.TempDir()
	nested := filepath.Join(root, "nested")
	if err := os.WriteFile(filepath.Join(root, "distinct"), make([]byte, 100), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(nested, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nested, "covered"), make([]byte, 10), 0o600); err != nil {
		t.Fatal(err)
	}

	results := NewLimiter(1).Measure(context.Background(), []Root{{
		Path: root, OverlapRoots: []string{nested},
	}}, nil)
	if len(results) != 1 || results[0].Err != nil {
		t.Fatalf("measurement = %#v, want one successful result", results)
	}
	if results[0].Bytes != 110 {
		t.Fatalf("measured bytes = %d, want full 110-byte footprint", results[0].Bytes)
	}
	if results[0].OverlappedBytes != 10 {
		t.Fatalf("overlapped bytes = %d, want nested 10-byte footprint", results[0].OverlappedBytes)
	}
}

func TestMeasureRejectsSymlinkAndSupportsMissingRoots(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(t.TempDir(), "target")
	if err := os.WriteFile(target, []byte("target"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}

	results := NewLimiter(1).Measure(context.Background(), []Root{{
		Path:          root,
		SymlinkPolicy: RejectSymlinks,
	}}, nil)
	if len(results) != 1 {
		t.Fatalf("result count = %d, want one root result", len(results))
	}
	if results[0].Err == nil {
		t.Fatal("symlink measurement succeeded, want an error")
	}

	missing := NewLimiter(1).Measure(context.Background(), []Root{{Path: filepath.Join(root, "missing"), MissingOK: true}}, nil)
	if len(missing) != 1 {
		t.Fatalf("missing result count = %d, want one root result", len(missing))
	}
	if missing[0].Err != nil || missing[0].Bytes != 0 {
		t.Fatalf("missing root result = %#v, want empty successful result", missing[0])
	}

	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	results = NewLimiter(1).Measure(cancelled, []Root{{Path: root}}, nil)
	if len(results) != 1 {
		t.Fatalf("cancelled result count = %d, want one root result", len(results))
	}
	if !errors.Is(results[0].Err, context.Canceled) {
		t.Fatalf("cancelled measurement error = %v, want context.Canceled", results[0].Err)
	}
}

func TestMeasureWithOptionsUsesRootSkipAndValidationHooks(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "included"), []byte("included"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "excluded"), []byte("excluded"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "included"), filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	validated := false
	results := NewLimiter(1).MeasureWithOptions(context.Background(), []Root{{
		Path: root,
		ShouldSkip: func(path string, _ os.DirEntry) (bool, error) {
			return filepath.Base(path) == "excluded", nil
		},
		Validate: func() error {
			validated = true
			return nil
		},
	}}, MeasureOptions{TolerateEntryErrors: true, CountExcluded: true}, nil)
	if len(results) != 1 || results[0].Err != nil {
		t.Fatalf("measurement = %#v, want one successful result", results)
	}
	if results[0].Bytes != int64(len("included")) || !validated {
		t.Fatalf("measurement = %#v, validated = %v", results[0], validated)
	}
	if results[0].Partial || results[0].SkippedCount != 0 || results[0].ExcludedCount != 2 {
		t.Fatalf("measurement = %#v, want two excluded entries without a partial result", results[0])
	}
}

func TestMeasureWithOptionsIgnoresMissingEntriesBelowRoot(t *testing.T) {
	root := t.TempDir()
	vanished := filepath.Join(root, "vanished")
	if err := os.WriteFile(vanished, []byte("gone"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "kept"), []byte("kept"), 0o600); err != nil {
		t.Fatal(err)
	}
	removed := false
	results := NewLimiter(1).MeasureWithOptions(context.Background(), []Root{{
		Path: root,
		ShouldSkip: func(path string, _ os.DirEntry) (bool, error) {
			if path == vanished && !removed {
				removed = true
				return false, os.Remove(path)
			}
			return false, nil
		},
	}}, MeasureOptions{IgnoreMissingEntries: true, TolerateEntryErrors: true, CountExcluded: true}, nil)
	if len(results) != 1 || results[0].Err != nil {
		t.Fatalf("measurement = %#v, want a successful result", results)
	}
	if results[0].Bytes != int64(len("kept")) || results[0].Partial || results[0].SkippedCount != 0 ||
		results[0].ExcludedCount != 0 || len(results[0].Warnings) != 0 {
		t.Fatalf("measurement = %#v, want only the remaining file without a warning", results[0])
	}
	if !removed {
		t.Fatal("fixture did not remove the file during scan planning")
	}

	missingRoot := filepath.Join(t.TempDir(), "missing")
	strict := NewLimiter(1).MeasureWithOptions(
		context.Background(), []Root{{Path: missingRoot}},
		MeasureOptions{IgnoreMissingEntries: true, TolerateEntryErrors: true}, nil,
	)
	if len(strict) != 1 || !errors.Is(strict[0].Err, os.ErrNotExist) {
		t.Fatalf("missing root measurement = %#v, want an unavailable root", strict)
	}
}

func TestMeasureWithOptionsGroupsToleratedReadIssuesAndBoundsSamples(t *testing.T) {
	options := MeasureOptions{TolerateEntryErrors: true, MaxWarnings: 20}
	var result partitionResult
	for index := 0; index < 12; index++ {
		path := filepath.Join("/tmp", "private", string(rune('a'+index)))
		if err := tolerateInfoError(Root{Path: "/tmp"}, path, os.ErrPermission, &result, options); err != nil {
			t.Fatalf("permission error %d: %v", index, err)
		}
	}
	if err := tolerateInfoError(
		Root{Path: "/tmp"}, "/tmp/read-failed", errors.New("read failed"), &result, options,
	); err != nil {
		t.Fatalf("read error: %v", err)
	}
	if !result.partial || result.skippedCount != 13 || len(result.issues) != 2 {
		t.Fatalf("partial=%t skipped=%d issues=%#v, want two grouped issue kinds", result.partial, result.skippedCount, result.issues)
	}
	if result.issues[0].Code != "permission_denied" || result.issues[0].Count != 12 ||
		len(result.issues[0].SamplePaths) != 10 {
		t.Fatalf("permission issue = %#v, want count 12 and 10 sample paths", result.issues[0])
	}
	if result.issues[1].Code != "read_failed" || result.issues[1].Count != 1 ||
		len(result.issues[1].SamplePaths) != 1 {
		t.Fatalf("read issue = %#v, want one sampled read error", result.issues[1])
	}
}

func TestMeasureWithOptionsCountsOnlyActuallySkippedEntries(t *testing.T) {
	empty := t.TempDir()
	results := NewLimiter(1).MeasureWithOptions(
		context.Background(),
		[]Root{{Path: empty}},
		MeasureOptions{TolerateEntryErrors: true, CountExcluded: true},
		nil,
	)
	if len(results) != 1 || results[0].Err != nil {
		t.Fatalf("empty root measurement = %#v, want one successful result", results)
	}
	if results[0].Bytes != 0 || results[0].Partial || results[0].SkippedCount != 0 {
		t.Fatalf("empty root measurement = %#v, want complete zero-byte result", results[0])
	}

	root := t.TempDir()
	nested := filepath.Join(root, "nested")
	if err := os.Mkdir(nested, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nested, "data"), []byte("nested data"), 0o600); err != nil {
		t.Fatal(err)
	}
	results = NewLimiter(1).MeasureWithOptions(
		context.Background(),
		[]Root{{Path: root}},
		MeasureOptions{TolerateEntryErrors: true, CountExcluded: true},
		nil,
	)
	if len(results) != 1 || results[0].Err != nil {
		t.Fatalf("nested root measurement = %#v, want one successful result", results)
	}
	if results[0].Bytes != int64(len("nested data")) || results[0].Partial || results[0].SkippedCount != 0 {
		t.Fatalf("nested root measurement = %#v, want complete nested-file result", results[0])
	}
}

func TestMeasureWithOptionsBuildsBoundedChildSummaryAndRemainder(t *testing.T) {
	root := t.TempDir()
	for name, size := range map[string]int{"alpha": 5, "delta": 5, "gamma": 3} {
		if err := os.WriteFile(filepath.Join(root, name), make([]byte, size), 0o600); err != nil {
			t.Fatalf("WriteFile(%s): %v", name, err)
		}
	}
	beta := filepath.Join(root, "beta")
	if err := os.Mkdir(beta, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(beta, "data"), make([]byte, 9), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "empty"), 0o700); err != nil {
		t.Fatal(err)
	}

	results := NewLimiter(2).MeasureWithOptions(
		context.Background(), []Root{{Path: root}},
		MeasureOptions{TolerateEntryErrors: true, CountExcluded: true, ChildSummaryLimit: 2}, nil,
	)
	if len(results) != 1 || results[0].Err != nil {
		t.Fatalf("measurement = %#v, want one successful result", results)
	}
	result := results[0]
	if result.Bytes != 22 {
		t.Fatalf("root bytes = %d, want 22", result.Bytes)
	}
	if len(result.Children) != 2 {
		t.Fatalf("children = %#v, want bounded top two", result.Children)
	}
	if result.Children[0].Name != "beta" || result.Children[0].Kind != "directory" ||
		result.Children[0].SizeBytes == nil || *result.Children[0].SizeBytes != 9 {
		t.Fatalf("largest child = %#v, want beta directory with 9 bytes", result.Children[0])
	}
	if result.Children[1].Name != "alpha" || result.Children[1].SizeBytes == nil || *result.Children[1].SizeBytes != 5 {
		t.Fatalf("second child = %#v, want alpha with 5 bytes", result.Children[1])
	}
	if result.OtherObservedBytes != 8 || result.OtherObservedCount != 3 {
		t.Fatalf("other observed = %d bytes / %d entries, want 8 / 3", result.OtherObservedBytes, result.OtherObservedCount)
	}
	if result.ChildSummaryStatus != ChildSummaryMeasured {
		t.Fatalf("child summary status = %q, want measured", result.ChildSummaryStatus)
	}
}

func TestMeasureWithOptionsLeavesSkippedChildSizeUnknown(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "known"), []byte("abc"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "known"), filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}

	results := NewLimiter(1).MeasureWithOptions(
		context.Background(), []Root{{Path: root, SymlinkPolicy: SkipSymlinks}},
		MeasureOptions{TolerateEntryErrors: true, CountExcluded: true, ChildSummaryLimit: 20}, nil,
	)
	if len(results) != 1 || results[0].Err != nil {
		t.Fatalf("measurement = %#v, want one successful result", results)
	}
	if len(results[0].Children) != 2 {
		t.Fatalf("children = %#v, want known file and skipped symlink", results[0].Children)
	}
	var link ChildEntry
	for _, child := range results[0].Children {
		if child.Name == "link" {
			link = child
		}
	}
	if link.Kind != "symlink" || link.SizeBytes != nil || link.Completeness != ChildSummaryPartial {
		t.Fatalf("link summary = %#v, want partial symlink with unknown size", link)
	}
	if results[0].ChildSummaryStatus != ChildSummaryMeasured || results[0].Partial ||
		results[0].ExcludedCount != 1 {
		t.Fatalf("measurement = %#v, want measured summary with one excluded link", results[0])
	}
}

func TestMeasureWithOptionsMarksVanishedChildIncomplete(t *testing.T) {
	root := t.TempDir()
	vanished := filepath.Join(root, "vanished")
	if err := os.WriteFile(vanished, []byte("old contents"), 0o600); err != nil {
		t.Fatal(err)
	}
	removed := false
	results := NewLimiter(1).MeasureWithOptions(
		context.Background(), []Root{{
			Path: root,
			ShouldSkip: func(path string, _ os.DirEntry) (bool, error) {
				if path == vanished && !removed {
					removed = true
					return false, os.Remove(path)
				}
				return false, nil
			},
		}},
		MeasureOptions{IgnoreMissingEntries: true, TolerateEntryErrors: true, ChildSummaryLimit: 20},
		nil,
	)
	if len(results) != 1 || results[0].Err != nil || results[0].Partial {
		t.Fatalf("measurement = %#v, want successful aggregate with a stale child omitted", results)
	}
	if len(results[0].Children) != 1 {
		t.Fatalf("children = %#v, want one incomplete vanished child", results[0].Children)
	}
	child := results[0].Children[0]
	if child.Name != "vanished" || child.SizeBytes != nil || child.Completeness != ChildSummaryPartial {
		t.Fatalf("vanished child = %#v, want partial with unknown size", child)
	}
}

func TestMeasureWithOptionsIgnoresVanishedEntriesFromMountGuard(t *testing.T) {
	for _, stage := range []string{"planning", "walking"} {
		t.Run(stage, func(t *testing.T) {
			root := t.TempDir()
			vanished := filepath.Join(root, "vanished")
			if err := os.WriteFile(vanished, []byte("old contents"), 0o600); err != nil {
				t.Fatal(err)
			}
			calls := 0
			results := NewLimiter(1).MeasureWithOptions(
				context.Background(), []Root{{
					Path: root,
					ShouldSkip: func(path string, _ os.DirEntry) (bool, error) {
						if path != vanished {
							return false, nil
						}
						calls++
						if (stage == "planning" && calls == 1) || (stage == "walking" && calls == 2) {
							if err := os.Remove(path); err != nil {
								return false, err
							}
							return false, os.ErrNotExist
						}
						return false, nil
					},
				}},
				MeasureOptions{IgnoreMissingEntries: true, TolerateEntryErrors: true, ChildSummaryLimit: 20},
				nil,
			)
			if len(results) != 1 || results[0].Err != nil || results[0].Partial {
				t.Fatalf("measurement = %#v, want successful aggregate with a stale child omitted", results)
			}
			if len(results[0].Children) != 1 {
				t.Fatalf("children = %#v, want one incomplete vanished child", results[0].Children)
			}
			child := results[0].Children[0]
			if child.Name != "vanished" || child.SizeBytes != nil || child.Completeness != ChildSummaryPartial {
				t.Fatalf("vanished child = %#v, want partial with unknown size", child)
			}
		})
	}
}

func TestMeasureWithOptionsKeepsRootValidationFailure(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "entry"), []byte("value"), 0o600); err != nil {
		t.Fatal(err)
	}
	rootChanged := errors.New("root mount changed")
	results := NewLimiter(1).MeasureWithOptions(
		context.Background(), []Root{{
			Path: root,
			Validate: func() error {
				return rootChanged
			},
		}},
		MeasureOptions{IgnoreMissingEntries: true, TolerateEntryErrors: true},
		nil,
	)
	if len(results) != 1 || !errors.Is(results[0].Err, rootChanged) {
		t.Fatalf("measurement = %#v, want root validation error %v", results, rootChanged)
	}
}

func TestMeasureWithOptionsCapsChildSummaryAtTwenty(t *testing.T) {
	root := t.TempDir()
	for index := range 25 {
		name := string(rune('a' + index))
		if err := os.WriteFile(filepath.Join(root, name), make([]byte, index+1), 0o600); err != nil {
			t.Fatalf("WriteFile(%s): %v", name, err)
		}
	}
	results := NewLimiter(4).MeasureWithOptions(
		context.Background(), []Root{{Path: root}},
		MeasureOptions{ChildSummaryLimit: 50}, nil,
	)
	if len(results) != 1 || results[0].Err != nil {
		t.Fatalf("measurement = %#v, want one successful result", results)
	}
	result := results[0]
	if len(result.Children) != 20 {
		t.Fatalf("child count = %d, want bounded top twenty", len(result.Children))
	}
	if result.Children[0].Name != "y" || result.Children[0].SizeBytes == nil || *result.Children[0].SizeBytes != 25 {
		t.Fatalf("largest child = %#v, want y with 25 bytes", result.Children[0])
	}
	if result.Bytes != 325 || result.OtherObservedBytes != 15 || result.OtherObservedCount != 5 {
		t.Fatalf("summary = %#v, want total 325 and remainder 15 bytes across 5 entries", result)
	}
}

func TestMeasureWithOptionsPreservesBytesFromInterruptedTolerantPartition(t *testing.T) {
	root := t.TempDir()
	partition := filepath.Join(root, "partition")
	if err := os.Mkdir(partition, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(partition, "a-known"), []byte("known bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(partition, "b-cancel"), []byte("unread bytes"), 0o600); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	results := NewLimiter(1).MeasureWithOptions(
		ctx,
		[]Root{{
			Path: root,
			ShouldSkip: func(path string, _ os.DirEntry) (bool, error) {
				if filepath.Base(path) == "b-cancel" {
					cancel()
				}
				return false, nil
			},
		}},
		MeasureOptions{TolerateEntryErrors: true, CountExcluded: true},
		nil,
	)
	if len(results) != 1 {
		t.Fatalf("result count = %d, want one result", len(results))
	}
	if !errors.Is(results[0].Err, context.Canceled) {
		t.Fatalf("interrupted measurement error = %v, want context.Canceled", results[0].Err)
	}
	if results[0].Bytes != int64(len("known bytes")) || !results[0].Partial {
		t.Fatalf("interrupted measurement = %#v, want preserved sampled bytes and partial status", results[0])
	}
}

func TestProgressTrackerNotifiesInSnapshotOrder(t *testing.T) {
	var (
		events                []Progress
		eventsMu              sync.Mutex
		firstCallbackStarted  = make(chan struct{})
		secondCallbackStarted = make(chan struct{})
		done                  = make(chan struct{}, 2)
	)
	tracker := &progressTracker{
		rootPartitions:  []int{2},
		rootCompleted:   []int{0},
		totalPartitions: 2,
		totalRoots:      1,
		notify: func(event Progress) {
			if event.Phase != PartitionCompleted {
				return
			}
			if event.PartitionIndex == 0 {
				close(firstCallbackStarted)
				select {
				case <-secondCallbackStarted:
				case <-time.After(250 * time.Millisecond):
				}
			}
			if event.PartitionIndex == 1 {
				close(secondCallbackStarted)
			}
			eventsMu.Lock()
			events = append(events, event)
			eventsMu.Unlock()
		},
	}

	go func() {
		tracker.partitionCompleted(partition{rootIndex: 0, partitionIndex: 0}, 1, nil)
		done <- struct{}{}
	}()
	select {
	case <-firstCallbackStarted:
	case <-time.After(time.Second):
		t.Fatal("first progress callback did not start")
	}
	go func() {
		tracker.partitionCompleted(partition{rootIndex: 0, partitionIndex: 1}, 1, nil)
		done <- struct{}{}
	}()
	for range 2 {
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Fatal("partition completion did not finish")
		}
	}

	eventsMu.Lock()
	defer eventsMu.Unlock()
	if len(events) != 2 || events[0].PartitionIndex != 0 || events[1].PartitionIndex != 1 {
		t.Fatalf("progress events = %#v, want partition order 0 then 1", events)
	}
}

func BenchmarkMeasureTrees(b *testing.B) {
	root := b.TempDir()
	for index := 0; index < 8; index++ {
		partition := filepath.Join(root, string(rune('a'+index)))
		if err := os.Mkdir(partition, 0o700); err != nil {
			b.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(partition, "data"), []byte("benchmark"), 0o600); err != nil {
			b.Fatal(err)
		}
	}
	roots := []Root{{Path: root}}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		results := NewLimiter(4).Measure(context.Background(), roots, nil)
		if results[0].Err != nil {
			b.Fatal(results[0].Err)
		}
	}
}
