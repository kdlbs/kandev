package backendapp

import (
	"context"
	"testing"
)

// @covers AC-TASKS-CARD-LATEST-MESSAGE-001.1
func TestTaskLatestMessageLoaderExistsOnlyWhileEnabled(t *testing.T) {
	_, _, _, taskRepo := newOfficeTaskAdapterHarnessWithTaskRepo(t)

	if taskLatestMessageLoader(taskRepo) != nil {
		t.Fatal("the projector must not read messages for a preview while the feature is off")
	}

	taskRepo.SetLatestMessageEnabled(true)
	load := taskLatestMessageLoader(taskRepo)
	if load == nil {
		t.Fatal("expected a loader while the feature is on")
	}
	messages, err := load(context.Background(), "unknown-task")
	if err != nil || len(messages) != 0 {
		t.Fatalf("load unknown task = %v, %v; want no messages", messages, err)
	}
}
