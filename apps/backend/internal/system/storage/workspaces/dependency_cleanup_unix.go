//go:build !windows

package workspaces

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

const dependencyDirectoryOpenFlags = unix.O_RDONLY | unix.O_DIRECTORY | unix.O_NOFOLLOW | unix.O_CLOEXEC

// RemoveDirectoryNoFollow opens every path component without following links and
// removes the target through directory descriptors. It is safe against a
// concurrent rename or symlink replacement redirecting deletion outside root.
func RemoveDirectoryNoFollow(ctx context.Context, root, target string) error {
	return removeDependencyDirectory(ctx, root, target)
}

// removeDependencyDirectory opens every path component with O_NOFOLLOW and removes
// entries through the resulting directory descriptors. This keeps a concurrent
// rename or symlink replacement from redirecting deletion outside the workspace.
func removeDependencyDirectory(ctx context.Context, root, target string) error {
	return removeDependencyDirectoryWithHook(ctx, root, target, nil)
}

// removeDependencyDirectoryWithHook is also used by the race regression test to
// replace the validated path after its descriptors have been opened.
func removeDependencyDirectoryWithHook(
	ctx context.Context,
	root, target string,
	afterOpen func(),
) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	relative, err := dependencyRelativePath(root, target)
	if err != nil {
		return err
	}
	rootFD, err := openDependencyDirectoryPath(root)
	if err != nil {
		return fmt.Errorf("open dependency workspace root: %w", err)
	}
	defer func() { _ = unix.Close(rootFD) }()

	parentFD, targetFD, err := openDependencyTarget(rootFD, relative)
	if err != nil {
		return err
	}
	defer func() { _ = unix.Close(targetFD) }()
	if parentFD != rootFD {
		defer func() { _ = unix.Close(parentFD) }()
	}
	if afterOpen != nil {
		afterOpen()
	}
	if err := removeUnixDependencyContents(ctx, targetFD); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// Unlinking through the parent descriptor with AT_REMOVEDIR cannot follow a
	// replacement symlink. The target's contents were removed through targetFD.
	if err := unix.Unlinkat(parentFD, filepath.Base(filepath.Clean(relative)), unix.AT_REMOVEDIR); err != nil && !errors.Is(err, unix.ENOENT) {
		return err
	}
	return nil
}

// removeQuarantinedTree deletes a quarantined workspace below trashRoot without
// following links. An already absent entry counts as deleted.
//
// Provider.roots validates symlinks from the common tasks/trash anchor downward,
// so Kandev home itself may sit beneath a symlinked ancestor (such as macOS
// /var -> /private/var). Canonicalize the validated trashRoot once before
// descriptor traversal so everything below it still uses O_NOFOLLOW.
func removeQuarantinedTree(ctx context.Context, trashRoot, target string) error {
	relative, err := dependencyRelativePath(trashRoot, target)
	if err != nil {
		return err
	}
	canonicalRoot, err := filepath.EvalSymlinks(trashRoot)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	canonicalTarget := filepath.Join(canonicalRoot, relative)
	if err := removeDependencyDirectory(ctx, canonicalRoot, canonicalTarget); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func dependencyRelativePath(root, target string) (string, error) {
	root = filepath.Clean(root)
	target = filepath.Clean(target)
	if !filepath.IsAbs(root) || !filepath.IsAbs(target) {
		return "", fmt.Errorf("dependency paths must be absolute")
	}
	relative, err := filepath.Rel(root, target)
	if err != nil {
		return "", fmt.Errorf("resolve dependency path: %w", err)
	}
	if relative == "." || filepath.IsAbs(relative) {
		return "", fmt.Errorf("dependency target must be below workspace root")
	}
	for _, part := range strings.Split(filepath.ToSlash(relative), "/") {
		if part == "" || part == "." || part == ".." {
			return "", fmt.Errorf("dependency target contains an unsafe path component")
		}
	}
	return relative, nil
}

func openDependencyDirectoryPath(path string) (int, error) {
	if !filepath.IsAbs(path) {
		return -1, fmt.Errorf("dependency workspace root must be absolute")
	}
	fd, err := unix.Open(string(filepath.Separator), dependencyDirectoryOpenFlags, 0)
	if err != nil {
		return -1, err
	}
	for _, part := range dependencyAbsolutePathComponents(path) {
		next, err := unix.Openat(fd, part, dependencyDirectoryOpenFlags, 0)
		if err != nil {
			_ = unix.Close(fd)
			return -1, err
		}
		_ = unix.Close(fd)
		fd = next
	}
	return fd, nil
}

func dependencyAbsolutePathComponents(path string) []string {
	clean := filepath.Clean(path)
	trimmed := strings.TrimPrefix(filepath.ToSlash(clean), "/")
	if trimmed == "" {
		return nil
	}
	parts := strings.Split(trimmed, "/")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		if part != "" && part != "." {
			result = append(result, part)
		}
	}
	return result
}

func openDependencyTarget(rootFD int, relative string) (parentFD, targetFD int, err error) {
	parts := strings.Split(filepath.ToSlash(relative), "/")
	parentFD = rootFD
	for index, part := range parts {
		next, openErr := unix.Openat(parentFD, part, dependencyDirectoryOpenFlags, 0)
		if openErr != nil {
			if parentFD != rootFD {
				_ = unix.Close(parentFD)
			}
			return -1, -1, openErr
		}
		if index == len(parts)-1 {
			return parentFD, next, nil
		}
		if parentFD != rootFD {
			_ = unix.Close(parentFD)
		}
		parentFD = next
	}
	return -1, -1, fmt.Errorf("dependency target is empty")
}

func removeUnixDependencyContents(ctx context.Context, dirFD int) error {
	names, err := readUnixDependencyNames(dirFD)
	if err != nil {
		return err
	}
	for _, name := range names {
		if err := removeUnixDependencyEntry(ctx, dirFD, name); err != nil {
			return err
		}
	}
	return nil
}

func readUnixDependencyNames(dirFD int) ([]string, error) {
	readFD, err := unix.Dup(dirFD)
	if err != nil {
		return nil, err
	}
	dir := os.NewFile(uintptr(readFD), "dependency-directory")
	if dir == nil {
		_ = unix.Close(readFD)
		return nil, fmt.Errorf("open dependency directory descriptor")
	}
	names, err := dir.Readdirnames(-1)
	_ = dir.Close()
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	return names, nil
}

func removeUnixDependencyEntry(ctx context.Context, dirFD int, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	var stat unix.Stat_t
	if err := fstatatUnixTreeEntry(dirFD, name, &stat); err != nil {
		if errors.Is(err, unix.ENOENT) {
			return nil
		}
		return err
	}
	if stat.Mode&unix.S_IFMT == unix.S_IFDIR {
		return removeUnixDependencySubdirectory(ctx, dirFD, name)
	}
	return unlinkUnixTreeEntry(dirFD, name, 0)
}

func fstatatUnixTreeEntry(dirFD int, name string, stat *unix.Stat_t) error {
	err := unix.Fstatat(dirFD, name, stat, unix.AT_SYMLINK_NOFOLLOW)
	if errors.Is(err, unix.EACCES) || errors.Is(err, unix.EPERM) {
		granted, grantErr := grantUnixOwnerDirectoryAccess(dirFD)
		if grantErr != nil {
			return errors.Join(err, grantErr)
		}
		if granted {
			err = unix.Fstatat(dirFD, name, stat, unix.AT_SYMLINK_NOFOLLOW)
		}
	}
	return err
}

// unlinkUnixTreeEntry removes name from dirFD, a directory inside the tree
// being removed. Tools such as Bazel and the Go module cache leave owner
// read-only directories, so a permission failure grants the owner access
// through the held descriptor and retries once. Permissions never change
// through a path, a symlink target, or a directory outside the removed tree.
func unlinkUnixTreeEntry(dirFD int, name string, flags int) error {
	err := unix.Unlinkat(dirFD, name, flags)
	if errors.Is(err, unix.EACCES) || errors.Is(err, unix.EPERM) {
		granted, grantErr := grantUnixOwnerDirectoryAccess(dirFD)
		if grantErr != nil {
			return errors.Join(err, grantErr)
		}
		if granted {
			err = unix.Unlinkat(dirFD, name, flags)
		}
	}
	if err != nil && !errors.Is(err, unix.ENOENT) {
		return err
	}
	return nil
}

func grantUnixOwnerDirectoryAccess(dirFD int) (bool, error) {
	var stat unix.Stat_t
	if err := unix.Fstat(dirFD, &stat); err != nil {
		return false, err
	}
	mode := uint32(stat.Mode)
	if stat.Uid != uint32(os.Geteuid()) || mode&unix.S_IRWXU == unix.S_IRWXU {
		return false, nil
	}
	if err := unix.Fchmod(dirFD, (mode&0o7777)|unix.S_IRWXU); err != nil {
		return false, err
	}
	return true, nil
}

func removeUnixDependencySubdirectory(ctx context.Context, parentFD int, name string) error {
	childFD, err := unix.Openat(parentFD, name, dependencyDirectoryOpenFlags, 0)
	if err != nil {
		return err
	}
	err = removeUnixDependencyContents(ctx, childFD)
	_ = unix.Close(childFD)
	if err != nil {
		return err
	}
	return unlinkUnixTreeEntry(parentFD, name, unix.AT_REMOVEDIR)
}
