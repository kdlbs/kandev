package gocache

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/kandev/kandev/internal/system/metrics"
)

type cleanupPhase uint8

const (
	cleanupDiscover cleanupPhase = iota
	cleanupDelete
)

const (
	cleanupReasonScanInvalidated = "cache_scan_invalidated"
	cleanupReasonInProgress      = "cleanup_in_progress"
	issueCacheParentChanged      = "cache_parent_changed"
)

var (
	// errCacheScanStale reports an ordinary cache-directory replacement that a
	// retained scan cannot continue through. Fresh discovery is safe.
	errCacheScanStale = errors.New("go-cache retained scan is stale")
	// errCacheScanInvalidated reports a directory identity mismatch detected
	// during removal. Mutation-time safety checks stay authoritative.
	errCacheScanInvalidated = errors.New("go-cache scan invalidated")
	// errCleanupEntryChanged reports a refreshed or replaced candidate that
	// invalidates the retained retention decision before further deletion.
	errCleanupEntryChanged = fmt.Errorf("%w: %s", errCacheScanInvalidated, cleanupEntryChangedReason)
	errCleanupRestartLimit = errors.New("go-cache scan restart limit reached")
)

type cleanupSession struct {
	cachePath              string
	adopted                bool
	maxBytes               int64
	identityKey            string
	identity               filesystemIdentityFunc
	root                   *os.Root
	rootInfo               os.FileInfo
	rootHandle             *cacheRootHandle
	filesystem             string
	stack                  []*cleanupFrame
	directories            map[string]os.FileInfo
	directoryOrder         []string
	directoriesValidated   bool
	validationActive       bool
	validationCursor       int
	validationParents      map[string]os.FileInfo
	retained               bool
	entries                []cleanupEntry
	nextDelete             int
	bytes                  int64
	phase                  cleanupPhase
	traversalDone          bool
	discoveryComplete      bool
	scanInvalidated        bool
	issues                 []string
	cause                  error
	scanTime               time.Time
	now                    func() time.Time
	diskUsage              func(context.Context, string) (metrics.DiskCapacity, error)
	candidates             cleanupCandidateHeap
	candidateCount         int
	sequence               uint64
	carriedGoal            int64
	targetBytes            int64
	selectionGoal          int64
	selectionSelectedBytes int64
	selectionReclaimed     int64
	selectionUnmet         bool
	selectionHotProtected  bool
	skippedChangedCount    int
	windowExhausted        bool
	windowRestart          bool
	deleteFailed           bool
	token                  string
	progress               uint64
	scanRestarts           int
}

type cleanupFrame struct {
	relative   string
	info       os.FileInfo
	reader     *os.File
	pending    []os.DirEntry
	pendingAt  int
	pendingErr error
}

func (p *Provider) cleanupContentsWithLimit(
	ctx context.Context,
	cachePath string,
	adopted bool,
	maxBytes int64,
	entryLimit int,
	identity filesystemIdentityFunc,
) (CleanupResult, error) {
	return p.cleanupContentsWithOptions(ctx, cachePath, adopted, maxBytes, entryLimit, "filesystem", identity)
}

func (p *Provider) cleanupContentsWithOptions(
	ctx context.Context,
	cachePath string,
	adopted bool,
	maxBytes int64,
	entryLimit int,
	identityKey string,
	identity filesystemIdentityFunc,
) (CleanupResult, error) {
	result := CleanupResult{Path: cachePath}
	if entryLimit <= 0 {
		entryLimit = cleanupEntryLimit
	}
	if identity == nil {
		identity = cacheFilesystemIdentity
	}
	cachePath = filepath.Clean(cachePath)
	rootHandle, err := p.openValidatedCacheRoot(cachePath, adopted, identity)
	if err != nil {
		return result, err
	}
	return p.cleanupContentsWithPreparedRoot(
		ctx, cachePath, adopted, maxBytes, entryLimit, identityKey, identity, rootHandle, 0, 0,
	)
}

func (p *Provider) cleanupContentsWithPreparedRoot(
	ctx context.Context,
	cachePath string,
	adopted bool,
	maxBytes int64,
	entryLimit int,
	identityKey string,
	identity filesystemIdentityFunc,
	rootHandle *cacheRootHandle,
	scanRestartLimit int,
	scanRestartCount int,
) (CleanupResult, error) {
	result := CleanupResult{Path: cachePath}
	if entryLimit <= 0 {
		entryLimit = cleanupEntryLimit
	}
	if identity == nil {
		identity = cacheFilesystemIdentity
	}
	cachePath = filepath.Clean(cachePath)
	p.cleanupMu.Lock()
	defer p.cleanupMu.Unlock()

	budget := &cleanupEntryBudget{remaining: entryLimit}
	session, result, err := p.prepareCleanupSession(
		ctx, result, cachePath, adopted, maxBytes, identityKey, identity, rootHandle, budget,
		scanRestartLimit, scanRestartCount,
	)
	if err != nil {
		return result, err
	}
	session, result, handled, passError, err := p.discoverCleanup(ctx, session, budget, result, scanRestartLimit)
	if handled {
		return result, err
	}
	return p.deleteCleanupPass(ctx, session, cachePath, budget, result, passError)
}

type cleanupEntryBudget struct {
	remaining int
}

func (b *cleanupEntryBudget) consume(count int) {
	b.remaining -= count
	if b.remaining < 0 {
		b.remaining = 0
	}
}

func (p *Provider) prepareCleanupSession(
	ctx context.Context,
	result CleanupResult,
	cachePath string,
	adopted bool,
	maxBytes int64,
	identityKey string,
	identity filesystemIdentityFunc,
	rootHandle *cacheRootHandle,
	budget *cleanupEntryBudget,
	scanRestartLimit int,
	scanRestartCount int,
) (*cleanupSession, CleanupResult, error) {
	session := p.cleanupState
	if session != nil && scanRestartLimit > 0 && scanRestartCount == 0 {
		session.scanRestarts = 0
	}
	if session != nil && !session.matches(cachePath, adopted, maxBytes, identityKey) {
		session.close()
		p.cleanupState = nil
		session = nil
	}
	if session != nil {
		rootHandle.close()
		restartRoot, err := p.reuseCleanupSession(
			ctx, session, cachePath, adopted, identity, budget, scanRestartLimit,
		)
		if errors.Is(err, errCleanupValidationPending) {
			result.BytesBefore = session.bytes
			result.BytesBeforeComplete = session.discoveryComplete
			result.Partial = true
			result.Reason = cleanupReasonInProgress
			result.Errors = session.errorsForPass(nil, "entry_limit_reached")
			return nil, result, issueError(result.Errors)
		}
		if err != nil {
			result.Partial = true
			if errors.Is(err, errCleanupRestartLimit) {
				result.Partial = false
				result.Reason = cleanupReasonRestartLimit
				result.Errors = nil
				result.scanRestarts = session.scanRestarts
				return nil, result, err
			}
			if ctx.Err() != nil {
				result.Errors = []string{cancellationIssue(err)}
			} else {
				result.Errors = []string{"cache_root_changed"}
			}
			return nil, result, err
		}
		if restartRoot != nil {
			rootHandle = restartRoot
			session = nil
		}
	}
	if session == nil {
		var err error
		session, err = newCleanupSessionWithRoot(
			cachePath, adopted, maxBytes, identityKey, identity, rootHandle,
		)
		if err != nil {
			return nil, result, err
		}
		session.scanRestarts = max(rootHandle.scanRestarts, scanRestartCount)
		session.now = p.cleanupNow
		session.diskUsage = p.cleanupDiskUsage
		session.scanTime = p.cleanupNow()
		p.cleanupState = session
	}
	if session.now == nil {
		session.now = p.cleanupNow
	}
	if session.diskUsage == nil {
		session.diskUsage = p.cleanupDiskUsage
	}
	return session, result, nil
}

// reuseCleanupSession validates the retained traversal before it resumes. A
// nil handle keeps the session. A non-nil handle is a freshly opened root for
// one restart after an ordinary directory replacement.
func (p *Provider) reuseCleanupSession(
	ctx context.Context,
	session *cleanupSession,
	cachePath string,
	adopted bool,
	identity filesystemIdentityFunc,
	budget *cleanupEntryBudget,
	scanRestartLimit int,
) (*cacheRootHandle, error) {
	err := session.verifyRoot()
	if err == nil {
		session.retained = true
		err = session.validateRetainedFrames(ctx)
	}
	if err == nil && session.traversalDone && !session.directoriesValidated {
		err = session.validateRetainedDirectories(ctx, budget)
	}
	if err == nil && session.traversalDone && session.directoriesValidated &&
		session.nextDelete == 0 && len(session.entries) > 0 {
		err = session.validateRetainedParentSnapshots()
	}
	if errors.Is(err, errCleanupValidationPending) {
		return nil, err
	}
	if errors.Is(err, errCacheScanStale) {
		if scanRestartLimit > 0 && session.scanRestarts >= scanRestartLimit {
			p.finishCleanupSession(session)
			return nil, errCleanupRestartLimit
		}
		restartCount := session.scanRestarts + 1
		p.finishCleanupSession(session)
		root, openErr := p.openValidatedCacheRoot(cachePath, adopted, identity)
		if openErr == nil {
			root.scanRestarts = restartCount
		}
		return root, openErr
	}
	if err != nil {
		p.finishCleanupSession(session)
		return nil, err
	}
	return nil, nil
}

func (p *Provider) deleteCleanupPass(
	ctx context.Context,
	session *cleanupSession,
	cachePath string,
	budget *cleanupEntryBudget,
	result CleanupResult,
	passError error,
) (CleanupResult, error) {
	changedBefore := session.skippedChangedCount
	removed, deleteErr := session.deleteCandidates(ctx, budget)
	result.ReclaimedBytes += removed
	session.selectionReclaimed += removed
	if deleteErr != nil {
		passError = errors.Join(passError, deleteErr)
	}
	result.BytesBefore = session.bytes
	result.BytesBeforeComplete = session.discoveryComplete
	result.scanRestarts = session.scanRestarts
	result.SkippedChangedCount = session.skippedChangedCount - changedBefore
	result.Errors = append([]string(nil), session.issues...)
	if session.scanInvalidated {
		return p.finishInvalidatedCleanup(session, result)
	}
	if session.nextDelete != len(session.entries) {
		result.Partial = true
		result.Reason = cleanupReasonInProgress
		result.Errors = boundedCleanupIssues(append(result.Errors, session.errorsForPass(passError, "entry_limit_reached")...))
		return result, session.failureForPass(passError, "entry_limit_reached")
	}
	if ctx.Err() == nil && !session.windowRestart && !session.deleteFailed {
		if pruneErr := session.pruneEmptyDirectories(ctx); pruneErr != nil {
			if errors.Is(pruneErr, errCacheScanInvalidated) {
				session.retireInvalidatedScan()
				return p.finishInvalidatedCleanup(session, result)
			}
			passError = errors.Join(passError, pruneErr)
		}
	}
	if session.windowRestart && ctx.Err() == nil && passError == nil && !session.deleteFailed &&
		session.selectionReclaimed < session.selectionGoal {
		remainingGoal := session.selectionGoal - session.selectionReclaimed
		if resetErr := session.resetDiscoveryForContinuation(remainingGoal); resetErr != nil {
			result.Partial = true
			result.Reason = cleanupReasonScanInvalidated
			result.Errors = boundedCleanupIssues(append(result.Errors, "cache_root_changed"))
			p.finishCleanupSession(session)
			return result, errors.Join(session.failure(), resetErr)
		}
		result.Partial = true
		result.Reason = cleanupReasonInProgress
		result.Errors = boundedCleanupIssues(append(result.Errors, session.errorsForPass(nil, "entry_limit_reached")...))
		return result, session.failureForPass(nil, "entry_limit_reached")
	}
	return p.finishCompletedCleanup(ctx, session, cachePath, budget, result, passError)
}

// finishInvalidatedCleanup retires a cursor whose directory identity changed
// during removal. Successfully removed bytes stay counted, and the next call
// starts fresh threshold discovery.
func (p *Provider) finishInvalidatedCleanup(
	session *cleanupSession,
	result CleanupResult,
) (CleanupResult, error) {
	result.BytesBefore = session.bytes
	result.BytesBeforeComplete = session.discoveryComplete
	result.scanRestarts = session.scanRestarts
	result.Partial = true
	result.Reason = cleanupReasonScanInvalidated
	result.Errors = boundedCleanupIssues(append([]string(nil), session.issues...))
	err := session.failure()
	p.finishCleanupSession(session)
	return result, err
}

func (p *Provider) finishCompletedCleanup(
	ctx context.Context,
	session *cleanupSession,
	cachePath string,
	budget *cleanupEntryBudget,
	result CleanupResult,
	passError error,
) (CleanupResult, error) {
	remaining := p.measureRemainingCleanup(ctx, session, cachePath, budget)
	if len(remaining.issues) == 0 {
		result.BytesAfter = newInt64(remaining.bytes)
	} else {
		result.Errors = append(result.Errors, remaining.issues...)
	}
	cleanupTargetUnmetReason(session, &result)
	result.Errors = boundedCleanupIssues(result.Errors)
	result.Partial = len(result.Errors) > 0 || passError != nil || ctx.Err() != nil
	if result.Partial && result.BytesAfter == nil {
		result.Reason = cleanupReasonMeasurementIncomplete
	}
	p.finishCleanupSession(session)
	if result.Partial {
		return result, errors.Join(session.failure(), passError, issueError(result.Errors))
	}
	return result, nil
}

func (p *Provider) measureRemainingCleanup(
	ctx context.Context,
	session *cleanupSession,
	cachePath string,
	budget *cleanupEntryBudget,
) cleanupSnapshot {
	if budget.remaining == 0 {
		return cleanupSnapshot{issues: []string{"entry_limit_reached"}}
	}
	remaining := scanCacheWithDescriptorIdentity(
		ctx, session.root, cachePath, session.filesystem, budget.remaining, session.identity,
		session.rootHandle.descriptorFilesystem, session.rootHandle.descriptorIdentity,
	)
	budget.consume(remaining.examined)
	return remaining
}

func (p *Provider) validateRetainedSession(
	ctx context.Context,
	session *cleanupSession,
	budget *cleanupEntryBudget,
	result *CleanupResult,
	scanRestartLimit int,
) (*cleanupSession, bool, bool, error) {
	err := session.validateRetainedDirectories(ctx, budget)
	if errors.Is(err, errCleanupValidationPending) {
		result.BytesBefore = session.bytes
		result.BytesBeforeComplete = session.discoveryComplete
		result.Partial = true
		result.Reason = cleanupReasonInProgress
		result.Errors = session.errorsForPass(nil, "entry_limit_reached")
		return session, true, false, issueError(result.Errors)
	}
	if errors.Is(err, errCacheScanStale) {
		fresh, restartErr := p.restartStaleCleanupSession(session, scanRestartLimit)
		if errors.Is(restartErr, errCleanupRestartLimit) {
			result.Reason = cleanupReasonRestartLimit
			result.Errors = nil
			result.Partial = false
			result.scanRestarts = session.scanRestarts
			return nil, true, false, restartErr
		}
		if restartErr == nil {
			return fresh, false, true, nil
		}
		result.Partial = true
		if ctx.Err() != nil {
			result.Errors = []string{cancellationIssue(restartErr)}
		} else {
			result.Errors = []string{"cache_root_changed"}
		}
		return nil, true, false, restartErr
	}
	if err != nil {
		result.BytesBefore = session.bytes
		result.BytesBeforeComplete = session.discoveryComplete
		p.finishCleanupSession(session)
		result.Partial = true
		if ctx.Err() != nil {
			result.Errors = []string{cancellationIssue(err)}
		} else {
			result.Errors = []string{"cache_root_changed"}
		}
		return nil, true, false, err
	}
	return session, false, false, nil
}

func (p *Provider) discoverCleanup(
	ctx context.Context,
	session *cleanupSession,
	budget *cleanupEntryBudget,
	result CleanupResult,
	scanRestartLimit int,
) (*cleanupSession, CleanupResult, bool, error, error) {
	passError := ctx.Err()
	for {
		if passError == nil && session.phase == cleanupDiscover && budget.remaining > 0 && !session.traversalDone {
			processed, discoverErr := session.discover(ctx, budget.remaining)
			budget.consume(processed)
			passError = discoverErr
		}
		if passError == nil && session.phase == cleanupDiscover && session.traversalDone &&
			session.retained && !session.directoriesValidated {
			var handled, restarted bool
			var err error
			session, handled, restarted, err = p.validateRetainedSession(
				ctx, session, budget, &result, scanRestartLimit,
			)
			if handled {
				return session, result, true, nil, err
			}
			if restarted {
				continue
			}
		}
		if passError == nil && session.phase == cleanupDiscover && session.traversalDone {
			session.planRetentionDeletion(ctx)
		}
		break
	}
	result.BytesBefore = session.bytes
	result.BytesBeforeComplete = session.discoveryComplete
	result.scanRestarts = session.scanRestarts
	if session.phase != cleanupDiscover {
		return session, result, false, passError, nil
	}
	if !session.traversalDone {
		result.Skipped = true
		result.Partial = true
		result.Reason = cleanupReasonIncompleteScan
		result.Errors = session.errorsForPass(passError, "entry_limit_reached")
		return session, result, true, nil, session.failureForPass(passError, "entry_limit_reached")
	}
	result.Partial = len(session.issues) > 0
	if !result.Partial {
		result.BytesAfter = newInt64(session.bytes)
	}
	p.finishCleanupSession(session)
	if result.Partial {
		result.Skipped = true
		result.Reason = cleanupReasonIncompleteScan
		result.Errors = append([]string(nil), session.issues...)
		return nil, result, true, nil, session.failure()
	}
	return nil, result, true, nil, nil
}

func (p *Provider) restartStaleCleanupSession(
	session *cleanupSession,
	scanRestartLimit int,
) (*cleanupSession, error) {
	if scanRestartLimit > 0 && session.scanRestarts >= scanRestartLimit {
		p.finishCleanupSession(session)
		return nil, errCleanupRestartLimit
	}
	cachePath, adopted := session.cachePath, session.adopted
	maxBytes, identityKey := session.maxBytes, session.identityKey
	identity := session.identity
	p.finishCleanupSession(session)
	rootHandle, err := p.openValidatedCacheRoot(cachePath, adopted, identity)
	if err != nil {
		return nil, err
	}
	fresh, err := newCleanupSessionWithRoot(
		cachePath, adopted, maxBytes, identityKey, identity, rootHandle,
	)
	if err != nil {
		return nil, err
	}
	fresh.now = p.cleanupNow
	fresh.diskUsage = p.cleanupDiskUsage
	fresh.scanTime = p.cleanupNow()
	fresh.scanRestarts = session.scanRestarts + 1
	p.cleanupState = fresh
	return fresh, nil
}
