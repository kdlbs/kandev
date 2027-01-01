//go:build darwin

package hostusage

import (
	"errors"

	"golang.org/x/sys/unix"
)

func exchangeFiles(from, to string) error {
	err := unix.RenamexNp(from, to, unix.RENAME_SWAP)
	if errors.Is(err, unix.ENOSYS) || errors.Is(err, unix.EINVAL) ||
		errors.Is(err, unix.ENOTSUP) || errors.Is(err, unix.EXDEV) {
		return errSnapshotExchangeUnsupported
	}
	return err
}
