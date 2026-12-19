package gocache

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/system/storage"
)

func newCleanupSessionWithRoot(
	cachePath string,
	adopted bool,
	maxBytes int64,
	identityKey string,
	identity filesystemIdentityFunc,
	rootHandle *cacheRootHandle,
) (*cleanupSession, error) {
	reader, err := rootHandle.root.Open(".")
	if err != nil {
		rootHandle.close()
		return nil, fmt.Errorf("open Go-cache root for cleanup: %w", err)
	}
	session := &cleanupSession{
		cachePath: cachePath, adopted: adopted, maxBytes: maxBytes, identityKey: identityKey,
		identity: identity, root: rootHandle.root, rootInfo: rootHandle.rootInfo,
		rootHandle: rootHandle, filesystem: rootHandle.filesystem,
		directories: make(map[string]os.FileInfo),
		stack:       []*cleanupFrame{{relative: "", info: rootHandle.rootInfo, reader: reader}},
		scanTime:    time.Now(),
		token:       newCleanupSessionToken(),
	}
	return session, nil
}

func newCleanupSessionToken() string {
	var buffer [16]byte
	if _, err := rand.Read(buffer[:]); err == nil {
		return hex.EncodeToString(buffer[:])
	}
	return fmt.Sprintf("%d-%d", os.Getpid(), time.Now().UnixNano())
}

func (s *cleanupSession) matches(cachePath string, adopted bool, maxBytes int64, identityKey string) bool {
	return s.cachePath == cachePath && s.adopted == adopted && s.maxBytes == maxBytes && s.identityKey == identityKey
}

func (s *cleanupSession) verifyRoot() error {
	return verifyAnchoredCacheRoot(s.rootHandle, s.adopted, s.identity)
}

// validateRetainedFrames proves every active directory frame still describes
// the directory reachable through the validated root. A replacement or removal
// is ordinary cache churn; an unsafe replacement or unavailable mount identity
// is a safety failure.
func (s *cleanupSession) validateRetainedFrames(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(s.stack) > cleanupMaxDepth {
		return errors.New("go-cache retained traversal exceeds the depth limit")
	}
	for index, frame := range s.stack {
		if index == 0 || frame.relative == "" {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := s.validateRetainedFrame(frame); err != nil {
			return err
		}
	}
	return nil
}

var errCleanupValidationPending = errors.New("go-cache directory validation needs another pass")

func (s *cleanupSession) validateRetainedDirectories(
	ctx context.Context,
	budget *cleanupEntryBudget,
) error {
	if budget == nil {
		return nil
	}
	if !s.validationActive {
		s.validationActive = true
		s.validationCursor = 0
		s.validationParents = make(map[string]os.FileInfo)
	}
	if len(s.validationParents) > 0 {
		if err := s.validateRetainedParentSnapshots(); err != nil {
			return err
		}
	}
	for s.validationCursor < len(s.directoryOrder) {
		if err := ctx.Err(); err != nil {
			return err
		}
		if budget.remaining <= 0 {
			return errCleanupValidationPending
		}
		relative := s.directoryOrder[s.validationCursor]
		s.validationCursor++
		s.progress++
		budget.consume(1)
		frame := &cleanupFrame{relative: relative, info: s.directories[relative]}
		if err := s.validateRetainedFrame(frame); err != nil {
			return err
		}
		if err := s.recordValidationParents(relative); err != nil {
			return err
		}
	}
	s.validationActive = false
	s.validationCursor = 0
	s.directoriesValidated = true
	return nil
}

func (s *cleanupSession) recordValidationParents(relative string) error {
	for parent := filepath.Dir(relative); ; parent = filepath.Dir(parent) {
		key := parent
		if key == "." || key == "" {
			key = "."
		}
		if _, exists := s.validationParents[key]; !exists {
			current, err := s.root.Lstat(key)
			if errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("%w: retained directory parent was removed", errCacheScanStale)
			}
			if err != nil {
				return err
			}
			if current.Mode()&os.ModeSymlink != 0 || !current.IsDir() {
				return errors.New("go-cache retained directory parent was replaced by an unsafe entry")
			}
			s.validationParents[key] = current
		}
		if key == "." {
			break
		}
	}
	return nil
}

func (s *cleanupSession) validateRetainedParentSnapshots() error {
	for relative, expected := range s.validationParents {
		current, err := s.root.Lstat(relative)
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("%w: retained directory parent was removed", errCacheScanStale)
		}
		if err != nil {
			return err
		}
		if current.Mode()&os.ModeSymlink != 0 || !current.IsDir() {
			return errors.New("go-cache retained directory parent was replaced by an unsafe entry")
		}
		if !os.SameFile(expected, current) || current.Size() != expected.Size() ||
			!current.ModTime().Equal(expected.ModTime()) {
			return fmt.Errorf("%w: retained directory parent changed", errCacheScanStale)
		}
	}
	return nil
}

func (s *cleanupSession) validateRetainedFrame(frame *cleanupFrame) error {
	current, err := s.root.Lstat(frame.relative)
	if errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("%w: retained directory was removed", errCacheScanStale)
	}
	if err != nil {
		return err
	}
	if current.Mode()&os.ModeSymlink != 0 || !current.IsDir() {
		return errors.New("go-cache retained directory was replaced by an unsafe entry")
	}
	if err := s.verifyEntryPathMount(frame.relative); err != nil {
		return err
	}
	if !os.SameFile(frame.info, current) {
		return fmt.Errorf("%w: retained directory was recreated", errCacheScanStale)
	}
	opened, err := s.root.Open(frame.relative)
	if errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("%w: retained directory was removed", errCacheScanStale)
	}
	if err != nil {
		return err
	}
	defer func() { _ = opened.Close() }()
	openedInfo, err := opened.Stat()
	if err != nil {
		return err
	}
	if !os.SameFile(frame.info, openedInfo) {
		return fmt.Errorf("%w: retained directory was recreated", errCacheScanStale)
	}
	descriptorIdentity, err := s.rootHandle.descriptorIdentity(opened)
	if err != nil {
		return err
	}
	if descriptorIdentity != s.rootHandle.descriptorFilesystem {
		return errors.New("go-cache retained directory crosses a mount boundary")
	}
	return s.verifyEntryPathMount(frame.relative)
}

func (s *cleanupSession) close() {
	for _, frame := range s.stack {
		_ = frame.reader.Close()
	}
	if s.rootHandle != nil {
		s.rootHandle.close()
	}
}

func (p *Provider) finishCleanupSession(session *cleanupSession) {
	session.close()
	if p.cleanupState == session {
		p.cleanupState = nil
	}
}

func (s *cleanupSession) discover(ctx context.Context, entryLimit int) (int, error) {
	processed := 0
	for processed < entryLimit && len(s.stack) > 0 {
		if err := ctx.Err(); err != nil {
			return processed, err
		}
		frame := s.stack[len(s.stack)-1]
		entry, err := frame.nextEntry()
		if errors.Is(err, io.EOF) {
			s.popFrame(frame)
			continue
		}
		if err != nil {
			s.addIssue("directory_read_failed", err)
			s.popFrame(frame)
			continue
		}
		if isProtectedCacheEntry(frame.relative, entry.Name()) {
			continue
		}
		processed++
		s.progress++
		s.discoverEntry(frame, entry)
	}
	if len(s.stack) == 0 {
		s.markTraversalDone()
	}
	if s.traversalDone && s.phase == cleanupDiscover && (!s.retained || s.directoriesValidated) {
		s.planRetentionDeletion(ctx)
	}
	return processed, nil
}

func (s *cleanupSession) discoverEntry(frame *cleanupFrame, entry os.DirEntry) {
	relative, info, ok := s.inspectFrameEntry(frame, entry)
	if !ok {
		return
	}
	if info.IsDir() {
		s.pushDirectory(relative, info)
		return
	}
	if !info.Mode().IsRegular() {
		s.addIssue("unsupported_entry_skipped", errors.New("unsupported Go-cache entry was preserved"))
		return
	}
	s.bytes = saturatingAdd(s.bytes, info.Size())
	s.trackCandidate(relative, info)
}

func (s *cleanupSession) inspectFrameEntry(frame *cleanupFrame, entry os.DirEntry) (string, os.FileInfo, bool) {
	relative := entry.Name()
	if frame.relative != "" {
		relative = filepath.Join(frame.relative, relative)
	}
	if relative == markerName || (frame.relative == "" && entry.Name() == fuzzDirectoryName) {
		return relative, nil, false
	}
	info, err := s.inspectEntry(relative)
	return relative, info, err == nil && info != nil
}

func (s *cleanupSession) inspectEntry(relative string) (os.FileInfo, error) {
	info, err := s.root.Lstat(relative)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		s.addIssue("entry_read_failed", err)
		return nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		s.addIssue("symlink_skipped", errors.New("go-cache symlink was preserved"))
		return nil, nil
	}
	if !info.IsDir() && !info.Mode().IsRegular() {
		return info, nil
	}
	opened, err := s.root.Open(relative)
	if err != nil {
		s.addIssue("entry_read_failed", err)
		return nil, err
	}
	defer func() { _ = opened.Close() }()
	openedInfo, err := opened.Stat()
	if err != nil || !os.SameFile(info, openedInfo) {
		if err == nil {
			err = errors.New("go-cache entry changed while opening")
		}
		s.addIssue("path_changed_or_unsafe", err)
		return nil, err
	}
	descriptorIdentity, err := s.rootHandle.descriptorIdentity(opened)
	if err != nil || descriptorIdentity != s.rootHandle.descriptorFilesystem {
		if err == nil {
			err = errors.New("go-cache entry crosses a mount boundary")
		}
		s.addIssue("filesystem_boundary_skipped", err)
		return nil, err
	}
	if err := s.verifyEntryPathMount(relative); err != nil {
		s.addIssue("filesystem_boundary_skipped", err)
		return nil, err
	}
	return info, nil
}

func (s *cleanupSession) verifyEntryPathMount(relative string) error {
	pathIdentity, err := s.identity(filepath.Join(s.cachePath, relative))
	if err != nil {
		return err
	}
	if pathIdentity != s.filesystem {
		return errors.New("go-cache mount boundary was preserved")
	}
	return nil
}

func (s *cleanupSession) pushDirectory(relative string, expected os.FileInfo) bool {
	if len(s.stack) >= cleanupMaxDepth {
		s.addIssue("directory_depth_limit_reached", errors.New("go-cache directory depth limit reached"))
		return false
	}
	reader, err := s.root.Open(relative)
	if err != nil {
		s.addIssue("directory_open_failed", err)
		return false
	}
	openedInfo, err := reader.Stat()
	if err != nil || !os.SameFile(expected, openedInfo) {
		_ = reader.Close()
		if err == nil {
			err = errors.New("go-cache directory changed while opening")
		}
		s.addIssue("path_changed_or_unsafe", err)
		return false
	}
	identity, err := s.identity(filepath.Join(s.cachePath, relative))
	descriptorIdentity, descriptorErr := s.rootHandle.descriptorIdentity(reader)
	if err != nil || identity != s.filesystem || descriptorErr != nil || descriptorIdentity != s.rootHandle.descriptorFilesystem {
		_ = reader.Close()
		if err == nil {
			err = descriptorErr
		}
		if err == nil {
			err = errors.New("go-cache mount boundary changed while opening")
		}
		s.addIssue("filesystem_boundary_skipped", err)
		return false
	}
	if _, exists := s.directories[relative]; !exists {
		s.directoryOrder = append(s.directoryOrder, relative)
	}
	s.directories[relative] = expected
	s.stack = append(s.stack, &cleanupFrame{relative: relative, info: expected, reader: reader})
	return true
}

func (s *cleanupSession) popFrame(frame *cleanupFrame) {
	_ = frame.reader.Close()
	s.stack = s.stack[:len(s.stack)-1]
	if frame.relative == "" {
		s.markTraversalDone()
		return
	}
	s.markTraversalDone()
}

func (s *cleanupSession) retireInvalidatedScan() {
	s.retireInvalidatedScanWith(issueCacheParentChanged)
}

func (s *cleanupSession) retireInvalidatedScanWith(issue string) {
	if s.scanInvalidated {
		return
	}
	s.scanInvalidated = true
	s.carriedGoal = 0
	s.selectionGoal = 0
	if len(s.issues) >= cleanupIssueLimit {
		s.issues[len(s.issues)-1] = issue
	} else {
		s.issues = append(s.issues, issue)
	}
	s.cause = errors.Join(s.cause, errCacheScanInvalidated)
}

func (s *cleanupSession) markTraversalDone() {
	if len(s.stack) != 0 {
		return
	}
	s.traversalDone = true
	if s.phase == cleanupDiscover {
		s.discoveryComplete = len(s.issues) == 0
	}
}

func (s *cleanupSession) shouldRemoveHotEntry(ctx context.Context) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	critical := s.diskIsCritical(ctx)
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if critical {
		return true, nil
	}
	s.protectRemainingHotEntries()
	return false, nil
}

func (s *cleanupSession) deleteCandidates(ctx context.Context, budget *cleanupEntryBudget) (int64, error) {
	removed := int64(0)
	processed := 0
	for s.nextDelete < len(s.entries) && budget.remaining > 0 {
		if err := ctx.Err(); err != nil {
			return removed, err
		}
		if processed%cleanupBatchSize == 0 {
			if err := s.verifyRoot(); err != nil {
				s.addIssue("cache_root_changed", err)
				return removed, err
			}
		}
		entry := s.entries[s.nextDelete]
		if cleanupEntryHot(entry.info, s.scanTime) {
			remove, err := s.shouldRemoveHotEntry(ctx)
			if err != nil {
				return removed, err
			}
			if !remove {
				break
			}
		}
		s.nextDelete++
		processed++
		s.progress++
		budget.consume(1)
		bytes, err := s.removeEntry(entry)
		removed += bytes
		if errors.Is(err, errCleanupEntryChanged) {
			s.retireInvalidatedScanWith(issuePathChangedOrUnsafe)
			return removed, nil
		}
		if errors.Is(err, errCacheScanInvalidated) {
			s.retireInvalidatedScan()
			return removed, nil
		}
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			s.addIssue(issuePathChangedOrUnsafe, err)
			s.deleteFailed = true
		}
	}
	return removed, nil
}

func isProtectedCacheEntry(directory, name string) bool {
	return directory == "" && (name == markerName || name == fuzzDirectoryName)
}

func (s *cleanupSession) removeEntry(entry cleanupEntry) (int64, error) {
	parent, closeParent, err := s.openEntryParent(entry.relative)
	if err != nil {
		return 0, err
	}
	if closeParent {
		defer func() { _ = parent.Close() }()
	}
	name := filepath.Base(entry.relative)
	if err := s.verifyRemovalTarget(parent, name, entry); err != nil {
		return 0, err
	}
	if err := parent.Remove(name); err != nil {
		return 0, err
	}
	return entry.bytes, nil
}

func (s *cleanupSession) verifyRemovalTarget(parent *os.Root, name string, entry cleanupEntry) error {
	current, err := parent.Lstat(name)
	if err != nil {
		return err
	}
	if current.Mode()&os.ModeSymlink != 0 || !cleanupEntryMatches(entry.info, current) {
		return errCleanupEntryChanged
	}
	opened, err := parent.Open(name)
	if err != nil {
		return err
	}
	openedInfo, statErr := opened.Stat()
	if statErr == nil && !cleanupEntryMatches(entry.info, openedInfo) {
		statErr = errCleanupEntryChanged
	}
	if statErr == nil {
		filesystem, identityErr := s.rootHandle.descriptorIdentity(opened)
		if identityErr != nil {
			statErr = fmt.Errorf("%w: go-cache entry mount identity unavailable: %v", errCacheScanInvalidated, identityErr)
		} else if filesystem != s.rootHandle.descriptorFilesystem {
			statErr = fmt.Errorf("%w: go-cache entry crossed a mount boundary before removal", errCacheScanInvalidated)
		}
	}
	_ = opened.Close()
	if statErr != nil {
		return statErr
	}
	pathIdentity, err := s.identity(filepath.Join(s.cachePath, entry.relative))
	if err != nil || pathIdentity != s.filesystem {
		if err == nil {
			err = errors.New("go-cache entry mount changed before removal")
		}
		return fmt.Errorf("%w: %v", errCacheScanInvalidated, err)
	}
	return nil
}

func cleanupEntryMatches(expected, current os.FileInfo) bool {
	if !os.SameFile(expected, current) {
		return false
	}
	if current.Size() != expected.Size() {
		return false
	}
	return current.ModTime().Equal(expected.ModTime())
}

func (s *cleanupSession) openEntryParent(relative string) (*os.Root, bool, error) {
	parentPath := filepath.Dir(relative)
	if parentPath == "." || parentPath == "" {
		return s.root, false, nil
	}
	current := s.root
	owned := false
	currentRelative := ""
	for _, component := range strings.Split(filepath.Clean(parentPath), string(filepath.Separator)) {
		parentRelative := component
		if currentRelative != "" {
			parentRelative = filepath.Join(currentRelative, component)
		}
		next, err := s.openEntryDirectory(current, component, parentRelative)
		if err != nil {
			if owned {
				_ = current.Close()
			}
			return nil, false, err
		}
		if owned {
			_ = current.Close()
		}
		current = next
		owned = true
		currentRelative = parentRelative
	}
	return current, owned, nil
}

func (s *cleanupSession) openEntryDirectory(parent *os.Root, component, relative string) (*os.Root, error) {
	if component == "" || component == "." || component == ".." {
		return nil, errors.New("invalid Go-cache parent path")
	}
	before, err := parent.Lstat(component)
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("%w: go-cache parent disappeared after scan", errCacheScanInvalidated)
	}
	if err != nil {
		return nil, err
	}
	if before.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("go-cache parent contains a symlink")
	}
	expected := s.directories[relative]
	if expected == nil || !os.SameFile(expected, before) {
		return nil, fmt.Errorf("%w: go-cache parent changed after scan", errCacheScanInvalidated)
	}
	next, err := parent.OpenRoot(component)
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("%w: go-cache parent disappeared after scan", errCacheScanInvalidated)
	}
	if err != nil {
		return nil, err
	}
	if err := s.verifyEntryDirectory(next, expected, relative); err != nil {
		_ = next.Close()
		return nil, err
	}
	return next, nil
}

func (s *cleanupSession) verifyEntryDirectory(next *os.Root, expected os.FileInfo, relative string) error {
	actual, err := next.Stat(".")
	if err != nil {
		return err
	}
	if !os.SameFile(expected, actual) {
		return fmt.Errorf("%w: go-cache parent changed while opening", errCacheScanInvalidated)
	}
	descriptorIdentity, err := cacheFilesystemIdentityFromRootWith(next, s.rootHandle.descriptorIdentity)
	if err != nil {
		return err
	}
	if descriptorIdentity != s.rootHandle.descriptorFilesystem {
		return fmt.Errorf("%w: go-cache parent crosses a mount boundary", errCacheScanInvalidated)
	}
	pathIdentity, err := s.identity(filepath.Join(s.cachePath, relative))
	if err != nil {
		return fmt.Errorf("%w: go-cache parent mount unavailable: %v", errCacheScanInvalidated, err)
	}
	if pathIdentity != s.filesystem {
		return fmt.Errorf("%w: go-cache parent mount changed", errCacheScanInvalidated)
	}
	return nil
}

func (s *cleanupSession) addIssue(issue string, cause error) {
	if len(s.issues) < cleanupIssueLimit {
		s.issues = append(s.issues, issue)
		s.cause = errors.Join(s.cause, cause)
	}
}

func (s *cleanupSession) errorsForPass(passError error, fallback string) []string {
	issues := append([]string(nil), s.issues...)
	if passError != nil {
		issues = append(issues, cancellationIssue(passError))
	} else if fallback != "" {
		issues = append(issues, fallback)
	}
	return boundedCleanupIssues(issues)
}

func (s *cleanupSession) failure() error {
	if s.cause != nil {
		return s.cause
	}
	if len(s.issues) > 0 {
		return issueError(s.issues)
	}
	return nil
}

func (s *cleanupSession) failureForPass(passError error, fallback string) error {
	return errors.Join(s.failure(), passError, issueError(s.errorsForPass(passError, fallback)))
}

func (f *cleanupFrame) nextEntry() (os.DirEntry, error) {
	if f.pendingAt < len(f.pending) {
		entry := f.pending[f.pendingAt]
		f.pendingAt++
		return entry, nil
	}
	if f.pendingErr != nil {
		err := f.pendingErr
		f.pendingErr = nil
		f.pending = nil
		f.pendingAt = 0
		return nil, err
	}
	f.pending, f.pendingErr = f.reader.ReadDir(cleanupBatchSize)
	f.pendingAt = 0
	return f.nextEntry()
}

func issueError(issues []string) error {
	if len(issues) == 0 {
		return nil
	}
	return errors.New(strings.Join(issues, ", "))
}

func saturatingAdd(left, right int64) int64 {
	if right > 0 && left > int64(^uint64(0)>>1)-right {
		return int64(^uint64(0) >> 1)
	}
	return left + right
}

// ContinuationStatus reports the live retained session identity and cumulative
// examination/deletion progress for a scheduled continuation decision.
func (p *Provider) ContinuationStatus() (string, uint64, bool) {
	p.cleanupMu.Lock()
	defer p.cleanupMu.Unlock()
	session := p.cleanupState
	if session == nil || session.token == "" {
		return "", 0, false
	}
	return session.token, session.progress, true
}

// CleanupContinuationWithSettings resumes only the matching live scheduled
// session after rechecking the latest policy under the shared mutation gate.
// It never creates a new session or starts a new sweep for a stale token.
func (p *Provider) continuationTarget(
	ctx context.Context,
	settings storage.StorageMaintenanceSettings,
) (string, bool, bool, error) {
	latest, err := p.loadSettings(ctx)
	if err != nil {
		return "", false, false, err
	}
	if latest != settings || !latest.Enabled || !latest.GoCache.Enabled {
		return "", false, false, nil
	}
	cachePath, adopted, err := p.cachePath(latest)
	if err != nil {
		return "", false, false, err
	}
	trashRoot := filepath.Clean(p.config.TrashDir)
	if !filepath.IsAbs(trashRoot) {
		return cachePath, false, false, fmt.Errorf("go-cache trash path must be absolute: %q", trashRoot)
	}
	if pathsOverlap(cachePath, trashRoot) {
		return cachePath, false, false, errors.New("go cache and Kandev trash must not contain each other")
	}
	return cachePath, adopted, true, nil
}

func continuationRestartFailure(
	ctx context.Context,
	result CleanupResult,
	err error,
) (CleanupResult, bool, error) {
	result.Partial = true
	if ctx.Err() != nil {
		result.Errors = []string{cancellationIssue(ctx.Err())}
	} else {
		result.Errors = []string{"cache_root_changed"}
	}
	return result, true, err
}

// CleanupContinuationWithSettings resumes only the matching live scheduled
// session after rechecking the latest policy under the shared mutation gate.
// It never creates a new session or starts a new sweep for a stale token.
func (p *Provider) CleanupContinuationWithSettings(
	ctx context.Context,
	settings storage.StorageMaintenanceSettings,
	token string,
) (CleanupResult, bool, error) {
	if token == "" {
		return CleanupResult{}, false, nil
	}
	cleanupCtx, cancel := context.WithTimeout(ctx, cleanupDeadline)
	defer cancel()
	release, err := p.config.Mutations.Acquire(cleanupCtx)
	if err != nil {
		return CleanupResult{Partial: true, Errors: []string{cancellationIssue(err)}}, false, err
	}
	defer release()
	cachePath, adopted, ok, err := p.continuationTarget(cleanupCtx, settings)
	if err != nil {
		return CleanupResult{Path: cachePath}, false, err
	}
	if !ok {
		return CleanupResult{}, false, nil
	}
	result := CleanupResult{Path: cachePath}
	p.cleanupMu.Lock()
	defer p.cleanupMu.Unlock()
	session := p.cleanupState
	if session == nil || session.token != token {
		return result, false, nil
	}
	if !session.matches(cachePath, adopted, settings.GoCache.MaxBytes, "filesystem") {
		p.finishCleanupSession(session)
		return result, false, nil
	}
	budget := &cleanupEntryBudget{remaining: p.cleanupEntryLimit()}
	restartRoot, err := p.reuseCleanupSession(cleanupCtx, session, cachePath, adopted, cacheFilesystemIdentity, budget)
	if errors.Is(err, errCleanupValidationPending) {
		result.BytesBefore = session.bytes
		result.BytesBeforeComplete = session.discoveryComplete
		result.Partial = true
		result.Reason = cleanupReasonInProgress
		result.Errors = session.errorsForPass(nil, "entry_limit_reached")
		return result, true, issueError(result.Errors)
	}
	if err != nil {
		return continuationRestartFailure(cleanupCtx, result, err)
	}
	if restartRoot != nil {
		restartRoot.close()
		return result, false, nil
	}
	session, result, handled, passError, discoverErr := p.discoverCleanup(cleanupCtx, session, budget, result)
	if handled {
		return result, true, discoverErr
	}
	result, finishErr := p.deleteCleanupPass(cleanupCtx, session, cachePath, budget, result, passError)
	return result, true, finishErr
}
