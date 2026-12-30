package journal

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	bolt "go.etcd.io/bbolt"
)

const (
	maximumReclaimFileBytes     int64 = 4 << 20
	minimumReclaimReusableBytes int64 = 512 << 10
)

var errReclaimSnapshotTooLarge = errors.New("journal snapshot exceeds reclamation size bound")

// ReclaimOutcome is the bounded result of one small-journal reclamation.
type ReclaimOutcome string

const (
	ReclaimCompacted  ReclaimOutcome = "compacted"
	ReclaimIneligible ReclaimOutcome = "ineligible"
	ReclaimNoCapacity ReclaimOutcome = "no_capacity"
	ReclaimNoGain     ReclaimOutcome = "no_gain"
	ReclaimBusy       ReclaimOutcome = "busy"
	ReclaimChanged    ReclaimOutcome = "changed"
	ReclaimCancelled  ReclaimOutcome = "cancelled"
	ReclaimFailed     ReclaimOutcome = "failed"
)

// ReclaimResult reports one attempt and the disk space it released.
type ReclaimResult struct {
	Outcome        ReclaimOutcome
	ReclaimedBytes int64
}

// Retryable reports whether foreground work prevented this attempt.
func (r ReclaimResult) Retryable() bool {
	return r.Outcome == ReclaimBusy || r.Outcome == ReclaimChanged
}

// reclaimCandidate is a complete copy of one source transaction. Its database
// stays open and locked until it replaces the source or is discarded.
type reclaimCandidate struct {
	source        *bolt.DB
	sourceTxID    int
	allocated     int64
	db            *bolt.DB
	path          string
	identity      os.FileInfo
	candidateSize int64
}

// discard removes the copy unless it replaced the source. The path can already
// belong to a new owner, so only the file that this candidate still has open is
// removed.
func (c *reclaimCandidate) discard() {
	if c == nil || c.db == nil {
		return
	}
	if current, err := os.Lstat(c.path); err == nil && os.SameFile(current, c.identity) {
		_ = os.Remove(c.path)
	}
	_ = c.db.Close()
}

// LastTransactionID identifies the last committed change to the journal.
func (j *Journal) LastTransactionID() (int, error) {
	if j == nil {
		return 0, ErrJournalClosed
	}
	j.mu.RLock()
	defer j.mu.RUnlock()
	db, err := j.dbLocked()
	if err != nil {
		return 0, err
	}
	return lastTransactionID(db)
}

func lastTransactionID(db *bolt.DB) (int, error) {
	var id int
	err := db.View(func(tx *bolt.Tx) error {
		id = tx.ID()
		return nil
	})
	return id, err
}

// reclaimPath names the only copy that the journal owner prepares. The owner
// holds the journal lock from open to close, so a copy that exists when a new
// owner takes the lock is always abandoned.
func reclaimPath(path string) string { return path + ".reclaim" }

// removeAbandonedReclaim deletes the copy of an owner that stopped before the
// swap. The caller must hold the journal lock.
func removeAbandonedReclaim(path string) error {
	info, err := os.Lstat(reclaimPath(path))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return nil
	}
	return os.Remove(reclaimPath(path))
}

// ReclaimSmall rewrites a small journal that is mostly free pages. These files
// stay below the size at which acknowledgment compacts a journal.
//
// The copy is prepared while normal operations continue. It replaces the
// journal only when no write committed since the copied transaction.
func (j *Journal) ReclaimSmall(ctx context.Context) (ReclaimResult, error) {
	return j.ReclaimSmallGuarded(ctx, nil)
}

// ReclaimSmallGuarded is ReclaimSmall with a guard that rechecks caller
// admission just before the prepared copy replaces the journal.
func (j *Journal) ReclaimSmallGuarded(ctx context.Context, allowSwap func() bool) (ReclaimResult, error) {
	if j == nil {
		return ReclaimResult{Outcome: ReclaimFailed}, ErrJournalClosed
	}
	result, err := j.reclaimSmall(ctx, allowSwap)
	if err != nil {
		result.Outcome = ReclaimFailed
		if ctx.Err() != nil {
			result.Outcome = ReclaimCancelled
		}
	}
	recordJournalReclaim(result)
	return result, err
}

func (j *Journal) reclaimSmall(ctx context.Context, allowSwap func() bool) (ReclaimResult, error) {
	candidate, outcome, err := j.prepareReclaim(ctx)
	if candidate != nil {
		defer candidate.discard()
	}
	if err != nil || outcome != "" {
		return ReclaimResult{Outcome: outcome}, err
	}
	return j.swapReclaimed(ctx, candidate, allowSwap)
}

// prepareReclaim returns a verified copy, or the reason why none was made.
func (j *Journal) prepareReclaim(ctx context.Context) (*reclaimCandidate, ReclaimOutcome, error) {
	j.mu.RLock()
	defer j.mu.RUnlock()
	db, err := j.dbLocked()
	if err != nil {
		return nil, "", err
	}
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	info, current, err := j.currentFileLocked()
	if err != nil {
		return nil, "", err
	}
	allocated, known := allocatedBytes(info)
	reusable := j.reusableJournalBytes(db)
	if j.config.ReadOnly || !current || !known || info.Size() > maximumReclaimFileBytes ||
		reusable < minimumReclaimReusableBytes || reusable < info.Size()/2 {
		return nil, ReclaimIneligible, nil
	}
	available, known, err := j.effectiveDiskCapacity(ctx)
	if err != nil {
		return nil, "", err
	}
	if !known || available < requiredDiskBytes(info.Size(), j.config.DiskReserveBytes, j.config.DiskWriteHeadroomBytes) {
		return nil, ReclaimNoCapacity, nil
	}
	candidate := &reclaimCandidate{
		source: db, allocated: allocated,
		path: reclaimPath(j.config.Path),
	}
	if outcome, err := j.prepareCandidate(ctx, candidate); err != nil || outcome != "" {
		return candidate, outcome, err
	}
	return candidate, "", nil
}

func (j *Journal) prepareCandidate(ctx context.Context, candidate *reclaimCandidate) (ReclaimOutcome, error) {
	if err := candidate.copySource(ctx, j.config.OpenTimeout); err != nil {
		if errors.Is(err, errReclaimSnapshotTooLarge) {
			return ReclaimIneligible, nil
		}
		return "", err
	}
	if candidate.candidateSize >= candidate.allocated {
		return ReclaimNoGain, nil
	}
	return "", nil
}

func (c *reclaimCandidate) copySource(ctx context.Context, openTimeout time.Duration) error {
	return c.source.View(func(source *bolt.Tx) error {
		if source.Size() > maximumReclaimFileBytes {
			return errReclaimSnapshotTooLarge
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		destination, identity, err := openDatabase(c.path, &bolt.Options{
			Timeout: openTimeout,
			OpenFile: func(name string, flags int, mode os.FileMode) (*os.File, error) {
				return os.OpenFile(name, flags|os.O_EXCL, mode)
			},
		})
		if err != nil {
			return fmt.Errorf("open reclaimed journal: %w", err)
		}
		c.db, c.identity = destination, identity
		c.sourceTxID = source.ID()
		if err := destination.Update(func(target *bolt.Tx) error {
			return source.ForEach(func(name []byte, bucket *bolt.Bucket) error {
				copied, err := target.CreateBucket(name)
				if err != nil {
					return err
				}
				return copyJournalBucket(ctx, copied, bucket)
			})
		}); err != nil {
			return fmt.Errorf("copy journal: %w", err)
		}
		info, err := os.Lstat(c.path)
		if err != nil {
			return err
		}
		c.candidateSize, _ = allocatedBytes(info)
		return nil
	})
}

func copyJournalBucket(ctx context.Context, target, source *bolt.Bucket) error {
	target.FillPercent = 1.0
	if err := target.SetSequence(source.Sequence()); err != nil {
		return err
	}
	return source.ForEach(func(key, value []byte) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if value != nil {
			return target.Put(key, value)
		}
		nested, err := target.CreateBucket(key)
		if err != nil {
			return err
		}
		return copyJournalBucket(ctx, nested, source.Bucket(key))
	})
}

// swapReclaimed replaces the journal with the candidate. The source stays open
// and locked until the rename succeeds, and the candidate is already locked, so
// no other process can own either file in between.
func (j *Journal) swapReclaimed(ctx context.Context, candidate *reclaimCandidate, allowSwap func() bool) (ReclaimResult, error) {
	if !j.mu.TryLock() {
		return ReclaimResult{Outcome: ReclaimBusy}, nil
	}
	defer j.mu.Unlock()
	db, err := j.dbLocked()
	if err != nil {
		return ReclaimResult{}, err
	}
	if err := ctx.Err(); err != nil {
		return ReclaimResult{}, err
	}
	_, current, err := j.currentFileLocked()
	if err != nil {
		return ReclaimResult{}, err
	}
	txID, err := lastTransactionID(db)
	if err != nil {
		return ReclaimResult{}, err
	}
	if !current || db != candidate.source || txID != candidate.sourceTxID {
		return ReclaimResult{Outcome: ReclaimChanged}, nil
	}
	if allowSwap != nil && !allowSwap() {
		return ReclaimResult{Outcome: ReclaimBusy}, nil
	}
	if err := os.Rename(candidate.path, j.config.Path); err != nil {
		return ReclaimResult{}, fmt.Errorf("replace reclaimed journal: %w", err)
	}
	j.db, j.file = candidate.db, candidate.identity
	j.pageSize = int64(candidate.db.Info().PageSize)
	candidate.db = nil
	result := ReclaimResult{Outcome: ReclaimCompacted, ReclaimedBytes: candidate.allocated - candidate.candidateSize}
	return result, errors.Join(syncDirectory(filepath.Dir(j.config.Path)), db.Close())
}

// currentFileLocked reports whether the canonical path is still the regular
// file that this journal opened.
func (j *Journal) currentFileLocked() (os.FileInfo, bool, error) {
	info, err := os.Lstat(j.config.Path)
	if err != nil {
		return nil, false, err
	}
	return info, info.Mode().IsRegular() && os.SameFile(info, j.file), nil
}

// openDatabase opens a bbolt file and returns its identity. It fails with a
// lock timeout when another owner replaced the file before the lock was taken,
// because writes to the replaced file would be lost.
func openDatabase(path string, options *bolt.Options) (*bolt.DB, os.FileInfo, error) {
	var opened *os.File
	openFile := options.OpenFile
	if openFile == nil {
		openFile = os.OpenFile
	}
	withIdentity := *options
	withIdentity.OpenFile = func(name string, flags int, mode os.FileMode) (*os.File, error) {
		file, err := openFile(name, flags, mode)
		opened = file
		return file, err
	}
	db, err := bolt.Open(path, 0o600, &withIdentity)
	if err != nil {
		return nil, nil, err
	}
	identity, err := opened.Stat()
	if err == nil {
		var current os.FileInfo
		if current, err = os.Stat(path); err == nil && !os.SameFile(identity, current) {
			err = bolt.ErrTimeout
		}
	}
	if err != nil {
		return nil, nil, errors.Join(err, db.Close())
	}
	return db, identity, nil
}
