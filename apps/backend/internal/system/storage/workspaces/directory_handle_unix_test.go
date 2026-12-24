//go:build !windows

package workspaces

import (
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"

	"golang.org/x/sys/unix"
)

// @covers AC-TASKS-DIRTY-WORKTREE-ARCHIVE-004.4
func TestReadUnixDependencyNamesRewindsPinnedDirectory(t *testing.T) {
	directory := t.TempDir()
	firstPath := filepath.Join(directory, "first.txt")
	if err := os.WriteFile(firstPath, []byte("first"), 0o600); err != nil {
		t.Fatalf("write first entry: %v", err)
	}

	dirFD, err := unix.Open(directory, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		t.Fatalf("open directory: %v", err)
	}
	t.Cleanup(func() { _ = unix.Close(dirFD) })

	names, err := readUnixDependencyNames(dirFD)
	if err != nil {
		t.Fatalf("read initial directory entries: %v", err)
	}
	sort.Strings(names)
	if want := []string{"first.txt"}; !reflect.DeepEqual(names, want) {
		t.Fatalf("initial directory entries = %v, want %v", names, want)
	}

	secondPath := filepath.Join(directory, "second.txt")
	if err := os.WriteFile(secondPath, []byte("second"), 0o600); err != nil {
		t.Fatalf("write second entry: %v", err)
	}

	names, err = readUnixDependencyNames(dirFD)
	if err != nil {
		t.Fatalf("rescan directory entries: %v", err)
	}
	sort.Strings(names)
	if want := []string{"first.txt", "second.txt"}; !reflect.DeepEqual(names, want) {
		t.Fatalf("rescanned directory entries = %v, want %v", names, want)
	}
	if err := unix.Fstat(dirFD, &unix.Stat_t{}); err != nil {
		t.Fatalf("original directory descriptor is unusable: %v", err)
	}
}

// This exercises the pinning guarantee through a symlink replacement of the
// managed base. It is Unix-only: it renames a directory tree while a child
// handle is pinned, which Windows refuses regardless of share flags, so the
// scenario cannot be reproduced there. The Windows pinning/identity guarantees
// are covered in directory_handle_windows_test.go and by
// TestDirectoryHandlePinsWorktreeAcrossPathReplacement.
func TestCreateDirectoryNoFollowPinsCreatedTaskRootBeforeMarkerWrite(t *testing.T) {
	parent := t.TempDir()
	tasksBase := filepath.Join(parent, "tasks")
	taskRoot := filepath.Join(tasksBase, "task-one")
	outside := filepath.Join(parent, "outside")
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatalf("mkdir outside: %v", err)
	}

	handle, err := CreateDirectoryNoFollow(tasksBase, taskRoot, 0o755)
	if err != nil {
		t.Fatalf("create task root: %v", err)
	}
	t.Cleanup(func() { _ = handle.Close() })

	archived := tasksBase + ".archived"
	if err := os.Rename(tasksBase, archived); err != nil {
		t.Fatalf("rename tasks base: %v", err)
	}
	if err := os.Symlink(outside, tasksBase); err != nil {
		t.Skipf("symlink creation is unavailable: %v", err)
	}

	if err := handle.VerifyPath(taskRoot); err == nil {
		t.Fatal("VerifyPath succeeded after the task root was replaced")
	}
	if err := WriteOwnershipMarkerNoFollow(handle, OwnershipMarker{
		TaskID:        "task-one",
		TaskDirName:   "task-one",
		LayoutVersion: LayoutVersionSemantic,
	}); err != nil {
		t.Fatalf("write marker through opened task root: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(outside, OwnershipMarkerFilename)); !os.IsNotExist(err) {
		t.Fatalf("marker escaped into replacement target: %v", err)
	}
}
