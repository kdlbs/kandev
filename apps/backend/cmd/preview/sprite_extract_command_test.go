package main

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	sprites "github.com/superfly/sprites-go"
)

func TestBundleExtractCommand(t *testing.T) {
	sprite := &sprites.Sprite{}
	const bundle = "/tmp/pending preview.tar.gz"
	script := buildExtractScript(3000, "https://preview.sprites.app")
	cmd := bundleExtractCommand(t.Context(), sprite, script, bundle)
	require.False(t, strings.Contains(strings.Join(cmd.Args, " "), script), "Sprite exec encodes argv in the request URL")
	require.NotNil(t, cmd.Stdin)
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("requires bash")
	}

	// Exercise the same transport without installing a bundle on the test host.
	script = "printf '%s' \"$1\"\n" + strings.Repeat("# padding\n", len(script)/10)
	cmd = bundleExtractCommand(t.Context(), sprite, script, bundle)
	local := exec.CommandContext(t.Context(), cmd.Path, cmd.Args[1:]...)
	local.Stdin = cmd.Stdin
	output, err := local.CombinedOutput()
	require.NoError(t, err)
	require.Equal(t, bundle, string(output))

	local = exec.CommandContext(t.Context(), cmd.Path, cmd.Args[1:]...)
	local.Stdin = strings.NewReader(script[:len(script)-1])
	output, err = local.CombinedOutput()
	require.Error(t, err)
	require.NotContains(t, string(output), bundle)
}
