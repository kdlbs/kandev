package db

import "hash/fnv"

// WorkspaceSecretLockKey coordinates workspace credential writes and deletion
// across stores. The existing namespace is stable across binary upgrades.
func WorkspaceSecretLockKey(workspaceID string) int64 {
	hash := fnv.New64a()
	_, _ = hash.Write([]byte("kandev-secret-transfer:" + workspaceID))
	return int64(hash.Sum64())
}
