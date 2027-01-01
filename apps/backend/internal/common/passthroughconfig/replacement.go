package passthroughconfig

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
)

// ReplaceOwned advances existing project entries under the same lock as
// preparation and cleanup. An edit must prove ownership of every entry it
// changes. A different helper's claim blocks even an otherwise valid edit.
func ReplaceOwned(ctx context.Context, workspace, owner string, paths []string, edit func(string, []byte) ([]byte, error)) error {
	if len(paths) == 0 {
		return ErrOwnershipConflict
	}
	// Local workspace writers take the config lock. Executor-local writers
	// use the registry lock. Hold both through readback and rollback.
	lock, err := Acquire(ctx, filepath.Join(workspace, paths[0]))
	if err != nil {
		return err
	}
	defer func() { _ = Release(lock) }()
	var changes []remoteFileChange
	return withRegistry(ctx, workspace, func(root *os.Root, entries registry) error {
		for _, path := range paths {
			change, err := captureRemoteFile(root, path)
			if err != nil {
				return err
			}
			entry := entries[path]
			if !change.canReplace(entry, owner) {
				return ErrOwnershipConflict
			}
			next, err := edit(path, change.original)
			if err != nil {
				return err
			}
			if bytes.Equal(next, change.original) {
				continue
			}
			change.written, err = atomicRootWriteInfo(root, path, next, change.before)
			if err != nil {
				return err
			}
			changes = append(changes, change)
			actual, err := root.ReadFile(path)
			if err != nil || !bytes.Equal(actual, next) {
				return ErrOwnershipConflict
			}
			if entry != nil {
				entry.Fingerprint = Fingerprint(next)
			}
		}
		return nil
	}, func(root *os.Root) error { return rollbackRemoteFiles(root, changes) })
}

func (change remoteFileChange) canReplace(entry *registryEntry, owner string) bool {
	if change.before == nil {
		return false
	}
	return entry == nil || (len(entry.Owners) == 1 && entry.Owners[owner] && entry.Fingerprint == Fingerprint(change.original))
}
