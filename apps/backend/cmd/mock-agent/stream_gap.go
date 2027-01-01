package main

import (
	"context"
	"os"
	"strings"
	"time"
)

const (
	streamGapSignalEnv      = "E2E_MOCK_AGENT_STREAM_GAP_SIGNAL_FILE"
	streamGapForeground     = "Watching the CI run in the background."
	streamGapWakeOne        = "Fixed a flaky test, opened a PR"
	streamGapWakeTwo        = "Main CI is green"
	streamGapFollowupPrompt = "continue polling the CI"
	streamGapFollowupReply  = "Main advanced, CI is running."
	streamGapWakeGap        = 6500 * time.Millisecond
)

// scenarioStreamGap emits two agent-started turns from a background worker so
// the E2E journey can lose the updates stream while they are written to the
// journal. A control file releases the worker only after the browser has
// disconnected and installed its stream hold.
func scenarioStreamGap(e *emitter) {
	e.text(streamGapForeground)
	signalFile := strings.TrimSpace(os.Getenv(streamGapSignalEnv))
	if signalFile == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	backgroundCtx, cancelWorker := context.WithCancel(ctx)
	background := &emitter{ctx: backgroundCtx, conn: e.conn, sid: e.sid}
	release := func() {}
	if e.registerDetachedWork != nil {
		release = e.registerDetachedWork(e.sid, func() {
			cancelWorker()
			cancel()
		})
	}
	go func() {
		defer release()
		defer cancel()
		defer cancelWorker()
		if err := waitForScriptFile(ctx, signalFile); err != nil {
			return
		}
		background.text(streamGapWakeOne)
		background.completeDetachedWork()
		if !waitForStreamGapDelay(ctx, streamGapWakeGap) {
			return
		}
		background.text(streamGapWakeTwo)
		background.completeDetachedWork()
		if !waitForStreamGapDelay(ctx, streamGapWakeGap) {
			return
		}
		_ = os.WriteFile(signalFile+".done", []byte("done"), 0o600)
	}()
}

func waitForStreamGapDelay(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C:
		return true
	case <-ctx.Done():
		return false
	}
}

func streamGapFollowupResponse(prompt string) (string, bool) {
	if strings.TrimSpace(prompt) != streamGapFollowupPrompt {
		return "", false
	}
	return streamGapFollowupReply, true
}
