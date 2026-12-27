package main

import (
	"context"
	"testing"

	acp "github.com/coder/acp-go-sdk"
)

func TestInitializeRecordsClientCompactionSupport(t *testing.T) {
	tests := []struct {
		name string
		req  acp.InitializeRequest
		want bool
	}{
		{name: "not advertised"},
		{
			name: "advertised",
			req: acp.InitializeRequest{ClientCapabilities: acp.ClientCapabilities{
				Session: &acp.ClientSessionCapabilities{Compaction: &acp.CompactionCapabilities{}},
			}},
			want: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			agent := &mockAgent{}
			if _, err := agent.Initialize(context.Background(), tt.req); err != nil {
				t.Fatalf("initialize: %v", err)
			}
			if got := agent.clientSupportsCompaction; got != tt.want {
				t.Fatalf("clientSupportsCompaction = %t, want %t", got, tt.want)
			}
		})
	}
}

func TestScenarioContextCompactionRequiresCapability(t *testing.T) {
	t.Run("without capability", func(t *testing.T) {
		e, updater := newTestEmitter()
		scenarioContextCompaction(e)
		for _, update := range updater.getUpdates() {
			if update.notification.Update.CompactionUpdate != nil || update.notification.Update.CompactionSummaryChunk != nil {
				t.Fatal("scenario emitted a compaction update without the client capability")
			}
		}
	})

	t.Run("with capability", func(t *testing.T) {
		e, updater := newTestEmitter()
		e.supportsCompaction = true
		scenarioContextCompaction(e)
		var updates, chunks int
		for _, frame := range updater.getUpdates() {
			if frame.notification.Update.CompactionUpdate != nil {
				updates++
			}
			if frame.notification.Update.CompactionSummaryChunk != nil {
				chunks++
			}
		}
		if updates != 3 || chunks != 2 {
			t.Fatalf("scenario emitted %d update frames and %d summary chunks, want 3 and 2", updates, chunks)
		}
	})
}

func TestScriptCompactionCanHoldAndSettle(t *testing.T) {
	e, updater := newTestEmitter()
	e.supportsCompaction = true

	executeScript(e, "", "e2e:compaction_start(\"compaction-live\")\ne2e:compaction_complete(\"compaction-live\")")

	updates := updater.getUpdates()
	if len(updates) != 3 {
		t.Fatalf("script emitted %d updates, want start, summary and completion", len(updates))
	}
	started := updates[0].notification.Update.CompactionUpdate
	if started == nil || string(started.Status) != "in_progress" {
		t.Fatalf("start update = %#v, want in_progress", started)
	}
	if updates[1].notification.Update.CompactionSummaryChunk == nil {
		t.Fatal("completion script did not emit summary content")
	}
	completed := updates[2].notification.Update.CompactionUpdate
	if completed == nil || string(completed.Status) != "completed" {
		t.Fatalf("completion update = %#v, want completed", completed)
	}
}
