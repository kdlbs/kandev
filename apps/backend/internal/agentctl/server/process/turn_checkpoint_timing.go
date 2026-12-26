package process

import (
	"context"
	"time"
)

type turnCheckpointCaptureTimings struct {
	lockWait      time.Duration
	indexBuild    time.Duration
	gitSubprocess time.Duration
}

type turnCheckpointCaptureTimingsContextKey struct{}

func turnCheckpointCaptureTimingsFrom(ctx context.Context) *turnCheckpointCaptureTimings {
	timings, _ := ctx.Value(turnCheckpointCaptureTimingsContextKey{}).(*turnCheckpointCaptureTimings)
	return timings
}

func addTurnCheckpointIndexBuildDuration(ctx context.Context, elapsed time.Duration) {
	if timings := turnCheckpointCaptureTimingsFrom(ctx); timings != nil {
		timings.indexBuild += elapsed
	}
}

func addTurnCheckpointGitSubprocessDuration(ctx context.Context, elapsed time.Duration) {
	if timings := turnCheckpointCaptureTimingsFrom(ctx); timings != nil {
		timings.gitSubprocess += elapsed
	}
}
