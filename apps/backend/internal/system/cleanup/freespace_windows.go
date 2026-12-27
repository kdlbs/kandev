//go:build windows

package cleanup

import (
	"errors"

	"golang.org/x/sys/windows"
)

func defaultFreeSpace(path string) (int64, error) {
	pointer, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	var freeToCaller, total, totalFree uint64
	if err := windows.GetDiskFreeSpaceEx(pointer, &freeToCaller, &total, &totalFree); err != nil {
		return 0, err
	}
	if freeToCaller > uint64(^uint64(0)>>1) {
		return 0, errors.New("available disk space exceeds int64")
	}
	return int64(freeToCaller), nil
}
