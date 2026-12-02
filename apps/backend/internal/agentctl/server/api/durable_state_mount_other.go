//go:build !linux

package api

// Non-Linux backends cannot inspect the mount table portably. Fail closed for
// destructive traversal; the next authenticated sweep can still remove state
// once a platform-specific check exists.
func durableStateHasNestedMount(root, target string) (bool, error) {
	return true, nil
}
