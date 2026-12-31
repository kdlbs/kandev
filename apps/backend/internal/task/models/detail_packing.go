package models

import "time"

// DetailPackingBatchOptions bounds one SQLite detail-packing transaction.
type DetailPackingBatchOptions struct {
	Now         time.Time
	Cutoff      time.Time
	MaxRows     int
	MaxBytes    int64
	WorkTimeout time.Duration
}

// DetailPackingBatchResult contains only aggregate counts and bytes.
type DetailPackingBatchResult struct {
	Candidates        int
	SessionsCompleted int
	RowsPacked        int
	RowsSkipped       int
	OriginalBytes     int64
	SummaryBytes      int64
	PackedBytes       int64
	Continuation      bool
}
