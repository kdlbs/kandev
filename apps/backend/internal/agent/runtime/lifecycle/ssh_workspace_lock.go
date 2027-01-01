package lifecycle

import (
	"context"
	"path"
	"strings"
	"sync"

	"golang.org/x/sync/semaphore"
)

const sshWorkspaceLockCapacity int64 = 1 << 30

// Directory names share a lock across host and root aliases. Collisions only
// serialize unrelated work; aliases cannot permit removal during launch.
type sshWorkspaceLocks struct {
	mu      sync.Mutex
	entries map[string]*sshWorkspaceLock
}

type sshWorkspaceLock struct {
	gate  *semaphore.Weighted
	users int
}

var sshWorkspaces sshWorkspaceLocks

func sshWorkspaceLockKey(directory string) string {
	if isWindowsRemotePath(directory) {
		directory = strings.ReplaceAll(directory, "\\", "/")
	}
	cleaned := path.Clean(directory)
	if !strings.EqualFold(path.Base(path.Dir(cleaned)), sshReclaimTasksSegment) {
		return ""
	}
	return strings.ToLower(path.Base(cleaned))
}

func (l *sshWorkspaceLocks) reference(key string) (*sshWorkspaceLock, func()) {
	l.mu.Lock()
	if l.entries == nil {
		l.entries = make(map[string]*sshWorkspaceLock)
	}
	entry := l.entries[key]
	if entry == nil {
		entry = &sshWorkspaceLock{gate: semaphore.NewWeighted(sshWorkspaceLockCapacity)}
		l.entries[key] = entry
	}
	entry.users++
	l.mu.Unlock()
	return entry, func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		entry.users--
		if entry.users == 0 {
			delete(l.entries, key)
		}
	}
}

func (l *sshWorkspaceLocks) acquireLaunch(ctx context.Context, directory string) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	key := sshWorkspaceLockKey(directory)
	if key == "" {
		return func() {}, nil
	}
	entry, unref := l.reference(key)
	if err := entry.gate.Acquire(ctx, 1); err != nil {
		unref()
		return nil, err
	}
	return func() { entry.gate.Release(1); unref() }, nil
}

func (l *sshWorkspaceLocks) tryRemoval(directory string) (func(), bool) {
	key := sshWorkspaceLockKey(directory)
	if key == "" {
		return func() {}, true
	}
	entry, unref := l.reference(key)
	if !entry.gate.TryAcquire(sshWorkspaceLockCapacity) {
		unref()
		return nil, false
	}
	return func() { entry.gate.Release(sshWorkspaceLockCapacity); unref() }, true
}

// TryLockSSHWorkspaceRemoval excludes all launches until the caller has checked
// ownership, inspected controllers, removed the directory and confirmed absence.
func TryLockSSHWorkspaceRemoval(directory string) (func(), bool) {
	return sshWorkspaces.tryRemoval(directory)
}
