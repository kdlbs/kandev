package system

import (
	"context"
	"time"

	"github.com/kandev/kandev/internal/system/maintenance"
)

const (
	// shrinkMinReusableBytes is the least unused space worth a shrink.
	shrinkMinReusableBytes = 1 << 30
	// shrinkMinReusableFraction is the unused share of the file that must be
	// reached, written as a divisor: reusable*4 >= database is at least 25 percent.
	shrinkMinReusableFraction = 4
	// shrinkReadTimeout bounds the file-space read so the route stays fast.
	shrinkReadTimeout = 250 * time.Millisecond
)

// shrinkSuggestion is the JSON view of a file that can be shrunk after a long run.
type shrinkSuggestion struct {
	FinishedAt    time.Time `json:"finished_at"`
	ReusableBytes int64     `json:"reusable_bytes"`
	DatabaseBytes int64     `json:"database_bytes"`
}

// fileSpaceReader reads the database file size and unused bytes. It fails when
// the engine has no such measure.
type fileSpaceReader func(ctx context.Context) (databaseBytes, reusableBytes int64, err error)

// readShrinkSuggestion returns a suggestion only after a long run has finished
// and the file space passes both limits. Until then the file is not read.
func readShrinkSuggestion(
	ctx context.Context,
	registry *maintenance.Registry,
	read fileSpaceReader,
) *shrinkSuggestion {
	finishedAt, ok := registry.LastLongRunFinishedAt()
	if !ok || read == nil {
		return nil
	}
	readCtx, cancel := context.WithTimeout(ctx, shrinkReadTimeout)
	defer cancel()
	databaseBytes, reusableBytes, err := read(readCtx)
	if err != nil || !shrinkLimitsMet(databaseBytes, reusableBytes) {
		return nil
	}
	return &shrinkSuggestion{
		FinishedAt:    finishedAt.UTC(),
		ReusableBytes: reusableBytes,
		DatabaseBytes: databaseBytes,
	}
}

// shrinkLimitsMet reports whether the unused space is at least 1 GiB and at
// least a quarter of a non-empty file.
func shrinkLimitsMet(databaseBytes, reusableBytes int64) bool {
	return databaseBytes > 0 &&
		reusableBytes >= shrinkMinReusableBytes &&
		reusableBytes*shrinkMinReusableFraction >= databaseBytes
}
