package lifecycle

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"
)

// installStubCursorCLI puts a cursor-agent on PATH that passes runtime
// detection, so a test does not depend on the host having Cursor installed.
func installStubCursorCLI(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the stub Cursor CLI uses a POSIX shell")
	}
	dir := t.TempDir()
	body := `#!/bin/sh
[ "$1" = "--version" ] || exit 1
printf '%s\n' '2026.06.04-5fd875e'
`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "cursor-agent"), []byte(body), 0o700))
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}
