package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	sprites "github.com/superfly/sprites-go"
)

func TestBundleExtractCommand(t *testing.T) {
	sprite := &sprites.Sprite{}
	bundle := filepath.Join(t.TempDir(), "pending preview.tar.gz")
	script := buildExtractScript(3000, "https://preview.sprites.app")
	cmd := bundleExtractCommand(t.Context(), sprite, script, bundle)
	require.False(t, strings.Contains(strings.Join(cmd.Args, " "), script), "Sprite exec encodes argv in the request URL")
	require.True(t, cmd.Stdin == nil, "Sprite exec must not depend on stdin")
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("requires bash")
	}

	// Exercise the same transport without installing a bundle on the test host.
	script = "printf '%s' \"$1\"\n" + strings.Repeat("# padding\n", len(script)/10)
	cmd = bundleExtractCommand(t.Context(), sprite, script, bundle)
	run := func(content string) (string, error) {
		t.Helper()
		require.NoError(t, os.WriteFile(bundle+".sh", []byte(content), 0o600))
		output, err := exec.CommandContext(t.Context(), cmd.Path, cmd.Args[1:]...).CombinedOutput()
		return string(output), err
	}
	output, err := run(script)
	require.NoError(t, err, output)
	require.Equal(t, bundle, output)

	for _, invalid := range []string{script[:len(script)-1], strings.Replace(script, "padding", "changed", 1)} {
		output, err = run(invalid)
		require.Error(t, err)
		require.NotContains(t, output, bundle)
		require.Contains(t, output, "checksum mismatch")
	}
}
