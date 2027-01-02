package process

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/common/ptyoutput"
	"github.com/stretchr/testify/require"
)

func TestSubscribeOutputCapturesReplayBeforeLiveOutput(t *testing.T) {
	runner, proc := newRunnerWithProcess(t, "process")
	proc.outputSubscribers = make(map[string]*ptyoutput.Queue)
	proc.outputDone = make(chan struct{})
	proc.buffer = newRingBuffer(1 << 20)
	proc.buffer.append(ProcessOutputChunk{Data: "replay"})

	replay, queue, release, err := runner.SubscribeOutput("process")
	require.NoError(t, err)
	require.Equal(t, []byte("replay"), replay)
	runner.bufferAndPublishOutput(proc, ProcessOutputChunk{Data: "live"}, []byte("live"))
	release()

	var output strings.Builder
	for {
		chunk, nextErr := queue.Next(context.Background())
		if errors.Is(nextErr, io.EOF) {
			break
		}
		require.NoError(t, nextErr)
		output.Write(chunk)
	}
	require.Equal(t, "live", output.String())
}
