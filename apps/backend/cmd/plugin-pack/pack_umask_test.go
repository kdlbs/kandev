//go:build linux || darwin

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPackToFileUmask(t *testing.T) {
	if raw := os.Getenv("KANDEV_PACK_TEST_UMASK"); raw != "" {
		mask, err := strconv.ParseUint(raw, 8, 32)
		require.NoError(t, err)
		syscall.Umask(int(mask))
		for _, platform := range []bool{false, true} {
			dir := writeTestPackageDir(t)
			out := filepath.Join(t.TempDir(), "out.tar.gz")
			require.NoError(t, packToFile(dir, out, platform))
			info, err := os.Stat(out)
			require.NoError(t, err)
			require.Equal(t, os.FileMode(0666&^mask), info.Mode().Perm())
			require.NoError(t, os.Chmod(out, 0640))
			require.NoError(t, packToFile(dir, out, platform))
			info, err = os.Stat(out)
			require.NoError(t, err)
			require.Equal(t, os.FileMode(0640), info.Mode().Perm())
		}
		return
	}
	for _, mask := range []int{0022, 0077} {
		t.Run(fmt.Sprintf("%03o", mask), func(t *testing.T) {
			cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestPackToFileUmask$")
			cmd.Env = append(os.Environ(), fmt.Sprintf("KANDEV_PACK_TEST_UMASK=%03o", mask))
			out, err := cmd.CombinedOutput()
			require.NoError(t, err, "%s", out)
		})
	}
}
