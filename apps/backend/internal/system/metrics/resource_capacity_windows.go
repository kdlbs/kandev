//go:build windows

package metrics

func installedMemoryBytes() uint64 {
	status, err := readMemoryStatus()
	if err != nil {
		return 0
	}
	return status.TotalPhys
}
