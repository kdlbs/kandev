//go:build !windows

package cleanup

import "syscall"

func defaultFreeSpace(path string) (int64, error) {
	var stat syscall.Statfs_t
	if err := syscall.Statfs(path, &stat); err != nil {
		return 0, err
	}
	size := uint64(stat.Bsize)
	if size == 0 {
		return 0, nil
	}
	available := stat.Bavail * size
	if available > ^uint64(0)>>1 {
		return int64(^uint64(0) >> 1), nil
	}
	return int64(available), nil
}
