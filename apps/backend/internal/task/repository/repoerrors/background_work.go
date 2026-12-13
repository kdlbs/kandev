package repoerrors

import "errors"

// ErrBackgroundWorkVersionConflict reports that a paired workload/run write
// was based on a workload revision that a concurrent writer already replaced.
var ErrBackgroundWorkVersionConflict = errors.New("background work version conflict")
