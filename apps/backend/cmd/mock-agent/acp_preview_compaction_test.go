package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWaitIdleCompactionSignalStopsOnContextCancellation(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Millisecond)
	defer cancel()
	if waitIdleCompactionSignal(ctx, filepath.Join(t.TempDir(), "missing"), "start-compaction") {
		t.Fatal("waitIdleCompactionSignal returned true without a signal file")
	}
	if ctx.Err() == nil {
		t.Fatal("waitIdleCompactionSignal returned before its context was done")
	}
}

func TestWaitIdleCompactionSignalObservesFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "start")
	if err := os.WriteFile(path, []byte("start-compaction"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !waitIdleCompactionSignal(t.Context(), path, "start-compaction") {
		t.Fatal("waitIdleCompactionSignal did not observe the signal file")
	}
}
