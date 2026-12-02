//go:build windows

package api

func durableStateSameFilesystem(root, child string) (bool, error) {
	return true, nil
}
