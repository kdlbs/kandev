//go:build unix

package api

import (
	"os"
	"syscall"
)

func durableStateSameFilesystem(root, child string) (bool, error) {
	rootInfo, err := os.Stat(root)
	if err != nil {
		return false, err
	}
	childInfo, err := os.Stat(child)
	if err != nil {
		return false, err
	}
	rootStat, ok := rootInfo.Sys().(*syscall.Stat_t)
	if !ok {
		return false, nil
	}
	childStat, ok := childInfo.Sys().(*syscall.Stat_t)
	if !ok {
		return false, nil
	}
	return rootStat.Dev == childStat.Dev, nil
}
