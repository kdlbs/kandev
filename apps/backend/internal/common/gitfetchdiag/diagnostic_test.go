package gitfetchdiag

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestContributionFetchDiagnosticParity(t *testing.T) {
	if _, err := exec.LookPath("awk"); err != nil {
		t.Skip("awk not available")
	}
	const ref = "refs/heads/topic"
	for _, tc := range []struct {
		name, stderr string
		want         Reason
	}{
		{"rpc timeout", "error: RPC failed; HTTP 504 curl 22\n", HTTP504},
		{"access denied", "fatal: unable to access 'https://host/repo/': The requested URL returned error: 403\n", AccessDenied},
		{"missing exact ref", missingPrefix + ref + "\n", MissingRef},
		{"different ref", missingPrefix + ref + "-other\n", Unknown},
		{"remote prose", "remote: " + missingPrefix + ref + "\n", Unknown},
		{"ambiguous", missingPrefix + ref + "\nerror: RPC failed; HTTP 504 curl 22\n", Unknown},
		{"repository not found", "fatal: unable to access 'https://host/repo/': The requested URL returned error: 404\n", Unknown},
		{"partial", missingPrefix + ref, Unknown},
		{"oversized", missingPrefix + ref + "\n" + strings.Repeat("x", captureLimit) + "\n", Unknown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var capture Capture
			_, _ = capture.Write([]byte(tc.stderr))
			require.Equal(t, tc.want, capture.Reason(ref))
			cmd := exec.Command("awk", "-v", "ref="+ref, PrepareClassifier())
			cmd.Stdin = strings.NewReader(tc.stderr + PrepareExitPrefix + "128\n")
			output, err := cmd.CombinedOutput()
			require.NoError(t, err, "%s", output)
			require.Equal(t, preparePrefix+tc.want.Message()+"\n", string(output))
		})
	}
}
