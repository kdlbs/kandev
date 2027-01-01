//go:build !linux && !darwin && !windows

package probe

// platformProcessTableReader returns nil on every platform without a
// process-table reader. ProbeBackgroundWorkloads treats a nil
// reader as always ResultUnknown.
func platformProcessTableReader() processTableReader {
	return nil
}

func currentProcessGroupID() (int, error) {
	return 0, errTurnProcessGroupInventoryUnavailable
}
