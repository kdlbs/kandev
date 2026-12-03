package sandbox

import (
	"errors"
	"os"
	"path/filepath"
)

var ErrInvalidPolicy = errors.New("sandbox policy is invalid")

func validRuntimeDirectory(dir string) bool {
	if !filepath.IsAbs(dir) || filepath.Clean(dir) != dir {
		return false
	}
	canonical, err := filepath.EvalSymlinks(dir)
	if err != nil || canonical != dir {
		return false
	}
	info, err := os.Stat(dir)
	return err == nil && info.IsDir() && info.Mode().Perm()&0077 == 0
}
