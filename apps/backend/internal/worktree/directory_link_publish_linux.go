package worktree

import "golang.org/x/sys/unix"

func publishPlatformDirectoryLink(staged, link string) error {
	return unix.Renameat2(unix.AT_FDCWD, staged, unix.AT_FDCWD, link, unix.RENAME_NOREPLACE)
}
