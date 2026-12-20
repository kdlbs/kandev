//go:build !darwin && !linux && !windows

package worktree

import "os"

func publishPlatformDirectoryLink(staged, link string) error {
	return os.Link(staged, link)
}
