package gocache

import (
	"container/heap"
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/system/metrics"
)

const (
	cleanupHotWindow          = time.Hour
	cleanupTargetDenominator  = 4
	cleanupTargetNumerator    = 3
	cleanupCandidateLimit     = 100_000
	cleanupReasonTargetUnmet  = "cleanup_target_unmet"
	cleanupIssueHotProtected  = "hot_entries_protected"
	cleanupIssueTargetUnmet   = "cleanup_target_unmet"
	issuePathChangedOrUnsafe  = "path_changed_or_unsafe"
	cleanupEntryChangedReason = "go-cache entry changed after scan"
)

type cleanupCandidate struct {
	entry    cleanupEntry
	hour     int64
	sequence uint64
	hot      bool
}

// cleanupCandidateHeap keeps the worst candidate to retain at the root: hot
// entries are evicted before cold ones, then newer hours and later entries.
type cleanupCandidateHeap []cleanupCandidate

func (h cleanupCandidateHeap) Len() int { return len(h) }
func (h cleanupCandidateHeap) Less(left, right int) bool {
	if h[left].hot != h[right].hot {
		return h[left].hot
	}
	if h[left].hour != h[right].hour {
		return h[left].hour > h[right].hour
	}
	return h[left].sequence > h[right].sequence
}
func (h cleanupCandidateHeap) Swap(left, right int) { h[left], h[right] = h[right], h[left] }
func (h *cleanupCandidateHeap) Push(value any)      { *h = append(*h, value.(cleanupCandidate)) }
func (h *cleanupCandidateHeap) Pop() any {
	old := *h
	item := old[len(old)-1]
	*h = old[:len(old)-1]
	return item
}

func retentionTargetBytes(maxBytes int64) int64 {
	if maxBytes <= 0 {
		return 0
	}
	return (maxBytes/cleanupTargetDenominator)*cleanupTargetNumerator +
		(maxBytes%cleanupTargetDenominator)*cleanupTargetNumerator/cleanupTargetDenominator
}

func cleanupEntryHot(info os.FileInfo, scanTime time.Time) bool {
	return !info.ModTime().Before(scanTime.Add(-cleanupHotWindow))
}

func cleanupCandidateHour(info os.FileInfo) int64 {
	return info.ModTime().UTC().Truncate(time.Hour).Unix()
}

func (p *Provider) cleanupNow() time.Time {
	if p.now != nil {
		return p.now()
	}
	return time.Now()
}

func (p *Provider) cleanupDiskUsage(ctx context.Context, path string) (metrics.DiskCapacity, error) {
	if p.diskUsage != nil {
		return p.diskUsage(ctx, path)
	}
	return metrics.DiskUsage(ctx, path)
}

func cleanupCandidatePreferred(candidate, current cleanupCandidate) bool {
	if candidate.hot != current.hot {
		return !candidate.hot
	}
	if candidate.hour != current.hour {
		return candidate.hour < current.hour
	}
	return candidate.sequence < current.sequence
}

func (s *cleanupSession) trackCandidate(relative string, info os.FileInfo) {
	s.candidateCount++
	s.sequence++
	candidate := cleanupCandidate{
		entry:    cleanupEntry{relative: relative, info: info, bytes: info.Size()},
		hour:     cleanupCandidateHour(info),
		sequence: s.sequence,
		hot:      cleanupEntryHot(info, s.scanTime),
	}
	if s.candidates.Len() < cleanupCandidateLimit {
		heap.Push(&s.candidates, candidate)
		return
	}
	if cleanupCandidatePreferred(candidate, s.candidates[0]) {
		heap.Pop(&s.candidates)
		heap.Push(&s.candidates, candidate)
	}
}

func sortedCleanupCandidates(candidates cleanupCandidateHeap) []cleanupCandidate {
	list := append([]cleanupCandidate(nil), candidates...)
	sort.Slice(list, func(left, right int) bool {
		if list[left].hour != list[right].hour {
			return list[left].hour < list[right].hour
		}
		return list[left].sequence < list[right].sequence
	})
	return list
}

func cleanupCapacityCritical(capacity metrics.DiskCapacity) bool {
	if capacity.TotalBytes == 0 || capacity.AvailableBytes >= capacity.TotalBytes {
		return false
	}
	if capacity.TotalBytes > math.MaxUint64/10 {
		return float64(capacity.AvailableBytes)/float64(capacity.TotalBytes) < 0.1
	}
	return capacity.AvailableBytes*10 < capacity.TotalBytes
}

func (s *cleanupSession) diskIsCritical(ctx context.Context) bool {
	usage := s.diskUsage
	if usage == nil {
		usage = metrics.DiskUsage
	}
	capacity, err := usage(ctx, s.cachePath)
	if err != nil {
		return false
	}
	return cleanupCapacityCritical(capacity)
}

func (s *cleanupSession) selectRetentionCandidates(
	ctx context.Context,
	candidates []cleanupCandidate,
	goal int64,
) ([]cleanupEntry, int64, bool) {
	selected := make([]cleanupEntry, 0, len(candidates))
	selectedBytes := int64(0)
	skippedHot := false
	for _, candidate := range candidates {
		if selectedBytes >= goal {
			break
		}
		if cleanupEntryHot(candidate.entry.info, s.scanTime) {
			skippedHot = true
			continue
		}
		selected = append(selected, candidate.entry)
		selectedBytes = saturatingAdd(selectedBytes, candidate.entry.bytes)
	}
	if selectedBytes < goal && skippedHot && s.diskIsCritical(ctx) {
		for _, candidate := range candidates {
			if selectedBytes >= goal {
				break
			}
			if !cleanupEntryHot(candidate.entry.info, s.scanTime) {
				continue
			}
			selected = append(selected, candidate.entry)
			selectedBytes = saturatingAdd(selectedBytes, candidate.entry.bytes)
		}
	}
	return selected, selectedBytes, skippedHot
}

func (s *cleanupSession) planRetentionDeletion(ctx context.Context) {
	if s.phase != cleanupDiscover || !s.traversalDone {
		return
	}
	target := retentionTargetBytes(s.maxBytes)
	active := s.carriedGoal > 0
	if !active && s.bytes <= s.maxBytes {
		return
	}
	s.targetBytes = target
	s.selectionReclaimed = 0
	s.selectionUnmet = false
	s.selectionHotProtected = false
	s.deleteFailed = false
	if s.bytes <= target {
		s.phase = cleanupDelete
		s.entries = nil
		s.nextDelete = 0
		s.selectionGoal = 0
		s.selectionSelectedBytes = 0
		s.windowExhausted = false
		s.windowRestart = false
		return
	}
	goal := s.bytes - target
	candidates := sortedCleanupCandidates(s.candidates)
	windowExhausted := s.candidateCount > len(s.candidates)
	selected, selectedBytes, skippedHot := s.selectRetentionCandidates(ctx, candidates, goal)
	windowRestart := windowExhausted && selectedBytes < goal && selectedBytes > 0
	s.phase = cleanupDelete
	s.entries = selected
	s.nextDelete = 0
	s.selectionGoal = goal
	s.selectionSelectedBytes = selectedBytes
	s.selectionUnmet = selectedBytes < goal && !windowRestart
	s.selectionHotProtected = s.selectionUnmet && skippedHot
	s.windowExhausted = windowExhausted
	s.windowRestart = windowRestart
}

func (s *cleanupSession) resetDiscoveryForContinuation(remainingGoal int64) error {
	for _, frame := range s.stack {
		_ = frame.reader.Close()
	}
	s.stack = nil
	reader, err := s.rootHandle.root.Open(".")
	if err != nil {
		return err
	}
	scanTime := time.Now()
	if s.now != nil {
		scanTime = s.now()
	}
	s.stack = []*cleanupFrame{{relative: "", info: s.rootHandle.rootInfo, reader: reader}}
	s.scanTime = scanTime
	s.directories = make(map[string]os.FileInfo)
	s.directoryOrder = nil
	s.directoriesValidated = false
	s.validationActive = false
	s.validationCursor = 0
	s.validationParents = nil
	s.bytes = 0
	s.candidates = nil
	s.candidateCount = 0
	s.sequence = 0
	s.phase = cleanupDiscover
	s.traversalDone = false
	s.discoveryComplete = false
	s.carriedGoal = remainingGoal
	s.entries = nil
	s.nextDelete = 0
	s.selectionGoal = 0
	s.selectionSelectedBytes = 0
	s.selectionReclaimed = 0
	s.selectionUnmet = false
	s.selectionHotProtected = false
	s.windowExhausted = false
	s.windowRestart = false
	s.deleteFailed = false
	s.targetBytes = 0
	return nil
}

func (s *cleanupSession) pruneEmptyDirectories(ctx context.Context) error {
	directories := make([]cleanupEntry, 0, len(s.directories))
	for relative, info := range s.directories {
		if !strings.ContainsRune(relative, filepath.Separator) {
			continue
		}
		directories = append(directories, cleanupEntry{relative: relative, info: info})
	}
	sort.Slice(directories, func(left, right int) bool {
		leftDepth := strings.Count(directories[left].relative, string(filepath.Separator))
		rightDepth := strings.Count(directories[right].relative, string(filepath.Separator))
		if leftDepth != rightDepth {
			return leftDepth > rightDepth
		}
		return directories[left].relative > directories[right].relative
	})
	for _, entry := range directories {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := s.verifyRoot(); err != nil {
			s.addIssue("cache_root_changed", err)
			return err
		}
		if err := s.removeEmptyDirectoryEntry(entry); errors.Is(err, errCacheScanInvalidated) {
			return err
		}
	}
	return nil
}

func (s *cleanupSession) removeEmptyDirectoryEntry(entry cleanupEntry) error {
	parent, closeParent, err := s.openEntryParent(entry.relative)
	if err != nil {
		return err
	}
	if closeParent {
		defer func() { _ = parent.Close() }()
	}
	name := filepath.Base(entry.relative)
	current, err := parent.Lstat(name)
	if err != nil {
		return err
	}
	if current.Mode()&os.ModeSymlink != 0 || !os.SameFile(entry.info, current) {
		return fmt.Errorf("%w: go-cache directory changed after scan", errCacheScanInvalidated)
	}
	pathIdentity, err := s.identity(filepath.Join(s.cachePath, entry.relative))
	if err != nil {
		return err
	}
	if pathIdentity != s.filesystem {
		return errors.New("go-cache directory mount changed")
	}
	return parent.Remove(name)
}

func (s *cleanupSession) protectRemainingHotEntries() {
	s.selectionUnmet = true
	s.selectionHotProtected = true
	s.windowRestart = false
	s.nextDelete = len(s.entries)
}

func cleanupTargetUnmetReason(session *cleanupSession, result *CleanupResult) {
	if result.BytesAfter != nil {
		if *result.BytesAfter > session.targetBytes && result.Reason == "" {
			result.Reason = cleanupReasonTargetUnmet
			if session.selectionHotProtected && session.selectionUnmet {
				result.Errors = append(result.Errors, cleanupIssueHotProtected)
			} else {
				result.Errors = append(result.Errors, cleanupIssueTargetUnmet)
			}
		}
		return
	}
	if session.selectionUnmet {
		result.Reason = cleanupReasonTargetUnmet
		if session.selectionHotProtected {
			result.Errors = append(result.Errors, cleanupIssueHotProtected)
		} else {
			result.Errors = append(result.Errors, cleanupIssueTargetUnmet)
		}
	}
}
