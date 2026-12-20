//go:build linux

package hostusage

import (
	"errors"

	"golang.org/x/sys/unix"
)

func exchangeFiles(from, to string) error {
	err := unix.Renameat2(unix.AT_FDCWD, from, unix.AT_FDCWD, to, unix.RENAME_EXCHANGE)
	if errors.Is(err, unix.ENOSYS) || errors.Is(err, unix.EINVAL) ||
		errors.Is(err, unix.ENOTSUP) || errors.Is(err, unix.EXDEV) {
		return errSnapshotExchangeUnsupported
	}
	return err
}
