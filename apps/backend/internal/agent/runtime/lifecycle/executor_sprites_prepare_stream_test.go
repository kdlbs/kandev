package lifecycle

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSpritePrepareOutputStreamStreamsRedactedChunks(t *testing.T) {
	secret := "ghp-s3cr3t"
	req := &ExecutorCreateRequest{
		ExecutorProfileResolved: true,
		ExecutorProfileConfig:   map[string]string{"sprites_github_login": "alex"},
		Env:                     map[string]string{"GH_TOKEN": secret},
	}
	var streamed []string
	stream := &spritePrepareOutputStream{req: req, onOutput: func(output string) { streamed = append(streamed, output) }}
	first := "downloading " + secret[:6]
	_, err := stream.Write([]byte(first))
	require.NoError(t, err)
	require.Len(t, streamed, 1, "the first output chunk is delivered before the command exits")
	_, err = stream.Write([]byte(secret[6:] + " complete"))
	require.NoError(t, err)
	require.Len(t, streamed, 2)
	require.NotContains(t, strings.Join(streamed, ""), secret)
	require.NotContains(t, strings.Join(streamed, ""), secret[6:])
	require.Contains(t, streamed[1], "[REDACTED] complete")
	require.Equal(t, first+secret[6:]+" complete", string(stream.Bytes()))
}

func TestSpritePrepareProgressKeepsPrepareOutputThroughRecovery(t *testing.T) {
	var streamed []string
	collector := &spritePrepareProgressCollector{
		onOutput: func(output string) { streamed = append(streamed, output) },
	}
	prepare := collector.callbackFor("runner prepare", "confirm.sh")
	prepare("cloning repository")
	if callback := collector.callbackFor("confirm.sh", "confirm.sh"); callback != nil {
		t.Fatal("stop confirmation streamed output over prepare progress")
	}
	required := collector.callbackFor("runner required", "confirm.sh")
	required("checking out task branch")
	if len(streamed) != 2 || streamed[1] != "cloning repository\nchecking out task branch" {
		t.Fatalf("progress updates = %#v, want prepare output followed by required-step output", streamed)
	}
}
