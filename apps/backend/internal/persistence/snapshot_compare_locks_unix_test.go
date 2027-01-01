//go:build darwin || linux

package persistence

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
)

// @covers AC-PLATFORM-SQLITE-SNAPSHOT-001.5
func TestCompareSQLiteCopyKeepsSourceDescriptorForPOSIXLocks(t *testing.T) {
	sourcePath := filepath.Join(t.TempDir(), "source.db")
	copyPath := filepath.Join(t.TempDir(), "copy.db")
	createSparseSQLitePair(t, sourcePath, copyPath, 4096, 4096)
	owner, err := os.OpenFile(sourcePath, os.O_RDWR, 0)
	if err != nil {
		t.Fatalf("open lock owner: %v", err)
	}
	defer func() { _ = owner.Close() }()
	if err := lockSQLiteFileByte(owner); err != nil {
		t.Fatalf("lock source byte: %v", err)
	}

	sourceHandle, err := compareSQLiteCopy(context.Background(), sourcePath, copyPath, 4096)
	if sourceHandle != nil {
		defer func() {
			if sourceHandle != nil {
				_ = sourceHandle.Close()
			}
		}()
	}
	if err != nil {
		t.Fatalf("compare SQLite copy: %v", err)
	}
	if sqliteFileLockAvailableInChild(t, sourcePath) {
		t.Fatal("child process acquired source lock while comparison descriptor remained open")
	}
	if err := sourceHandle.Close(); err != nil {
		t.Fatalf("close retained source descriptor: %v", err)
	}
	sourceHandle = nil
	if !sqliteFileLockAvailableInChild(t, sourcePath) {
		t.Fatal("closing a source descriptor did not release the process lock")
	}
}

func TestSQLitePOSIXLockProbeChild(t *testing.T) {
	path := os.Getenv("KANDEV_SQLITE_LOCK_PROBE_PATH")
	if path == "" {
		return
	}
	file, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := lockSQLiteFileByte(file); err != nil {
		if errors.Is(err, syscall.EACCES) || errors.Is(err, syscall.EAGAIN) {
			os.Exit(2)
		}
		t.Fatal(err)
	}
}

func sqliteFileLockAvailableInChild(t *testing.T, path string) bool {
	t.Helper()
	command := exec.Command(os.Args[0], "-test.run=^TestSQLitePOSIXLockProbeChild$")
	command.Env = append(os.Environ(), "KANDEV_SQLITE_LOCK_PROBE_PATH="+path)
	err := command.Run()
	if err == nil {
		return true
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && exitErr.ExitCode() == 2 {
		return false
	}
	t.Fatalf("child lock probe failed unexpectedly: %v", err)
	return false
}

func lockSQLiteFileByte(file *os.File) error {
	lock := syscall.Flock_t{Type: syscall.F_WRLCK, Whence: int16(io.SeekStart), Start: 0, Len: 1}
	return syscall.FcntlFlock(file.Fd(), syscall.F_SETLK, &lock)
}
