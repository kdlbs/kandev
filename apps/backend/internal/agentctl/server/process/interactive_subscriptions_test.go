package process

import (
	"context"
	"errors"
	"io"
	"strings"
	"sync"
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

func TestSubscribeOutputConcurrentWithPublishDoesNotLoseOrRepeat(t *testing.T) {
	for range 100 {
		runner, proc := newRunnerWithProcess(t, "process")
		proc.outputSubscribers = make(map[string]*ptyoutput.Queue)
		proc.outputDone = make(chan struct{})
		proc.buffer = newRingBuffer(1 << 20)
		proc.buffer.append(ProcessOutputChunk{Data: "replay"})

		start := make(chan struct{})
		type subscription struct {
			replay  []byte
			queue   *ptyoutput.Queue
			release func()
			err     error
		}
		result := make(chan subscription, 1)
		var publishers sync.WaitGroup
		publishers.Add(1)
		go func() {
			defer publishers.Done()
			<-start
			runner.bufferAndPublishOutput(proc, ProcessOutputChunk{Data: "live"}, []byte("live"))
		}()
		go func() {
			<-start
			replay, queue, release, err := runner.SubscribeOutput("process")
			result <- subscription{replay: replay, queue: queue, release: release, err: err}
		}()
		close(start)

		sub := <-result
		if sub.err != nil {
			t.Fatalf("SubscribeOutput() error = %v", sub.err)
		}
		publishers.Wait()
		sub.release()
		var live strings.Builder
		for {
			chunk, err := sub.queue.Next(context.Background())
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatalf("read subscribed output: %v", err)
			}
			live.Write(chunk)
		}
		if got := string(sub.replay) + live.String(); got != "replaylive" {
			t.Fatalf("joined replay and live output = %q, want %q", got, "replaylive")
		}
	}
}
