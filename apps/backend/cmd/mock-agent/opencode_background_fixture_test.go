package main

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	acp "github.com/coder/acp-go-sdk"
)

type openCodeFixtureUpdater struct {
	notifications []acp.SessionNotification
}

func (u *openCodeFixtureUpdater) SessionUpdate(_ context.Context, n acp.SessionNotification) error {
	u.notifications = append(u.notifications, n)
	return nil
}

func (u *openCodeFixtureUpdater) RequestPermission(context.Context, acp.RequestPermissionRequest) (acp.RequestPermissionResponse, error) {
	return acp.RequestPermissionResponse{}, nil
}

func readOpenCodeFixtureFrames(t *testing.T, file *os.File) []map[string]any {
	t.Helper()
	if _, err := file.Seek(0, 0); err != nil {
		t.Fatalf("seek fixture frames: %v", err)
	}
	var frames []map[string]any
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		var frame map[string]any
		if err := json.Unmarshal(scanner.Bytes(), &frame); err != nil {
			t.Fatalf("decode fixture frame %q: %v", scanner.Text(), err)
		}
		frames = append(frames, frame)
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("scan fixture frames: %v", err)
	}
	return frames
}

func TestOpenCodeNestedChildFixtureRequiresOptIn(t *testing.T) {
	updater := &openCodeFixtureUpdater{}
	e := &emitter{ctx: context.Background(), conn: updater, sid: "root"}
	emitOpenCodeNestedChildFixture(e)
	if len(updater.notifications) != 1 {
		t.Fatalf("opt-out notifications = %d, want one refusal text", len(updater.notifications))
	}
	if got := updater.notifications[0].Update.AgentMessageChunk; got == nil ||
		got.Content.Text == nil || !strings.Contains(got.Content.Text.Text, "not enabled") {
		t.Fatalf("opt-out update = %#v, want not-enabled text", updater.notifications[0].Update)
	}
}

func TestOpenCodeNestedChildFixtureEmitsNestedFramesOnOptIn(t *testing.T) {
	t.Setenv(mockOpenCodeChildSignalEnv, "")
	file, err := os.CreateTemp(t.TempDir(), "opencode-child-frames-*.jsonl")
	if err != nil {
		t.Fatalf("create fixture output: %v", err)
	}
	defer func() { _ = file.Close() }()
	updater := &openCodeFixtureUpdater{}
	e := &emitter{
		ctx: context.Background(), conn: updater, rawOut: newSerializedACPWriter(file),
		sid: "root", openCodeChildUpdates: true,
	}
	emitOpenCodeNestedChildFixture(e)

	frames := readOpenCodeFixtureFrames(t, file)
	if len(frames) != 6 {
		t.Fatalf("child update frames = %d, want 6", len(frames))
	}
	for _, frame := range frames {
		if frame["method"] != "opencode/session/child_update" {
			t.Fatalf("frame method = %#v, want opencode/session/child_update", frame["method"])
		}
		params, ok := frame["params"].(map[string]any)
		if !ok || params["rootSessionId"] != "root" {
			t.Fatalf("frame params = %#v, want root-bound envelope", frame["params"])
		}
	}
	first, _ := frames[0]["params"].(map[string]any)
	if first["childSessionId"] != "ses_e2e_child_explore" || first["status"] != "created" {
		t.Fatalf("first status = %#v, want outer created", first)
	}
	inner, _ := frames[4]["params"].(map[string]any)
	if inner["childSessionId"] != "ses_e2e_child_check" || inner["parentSessionId"] != "ses_e2e_child_explore" ||
		inner["depth"] != float64(2) {
		t.Fatalf("inner status = %#v, want depth-2 nested child", inner)
	}
	if len(updater.notifications) != 3 {
		t.Fatalf("prompt notifications = %d, want outer launch, outer result, and text", len(updater.notifications))
	}
	last := updater.notifications[len(updater.notifications)-1].Update.AgentMessageChunk
	if last == nil || last.Content.Text == nil || last.Content.Text.Text != "Started two nested OpenCode children." {
		t.Fatalf("last prompt update = %#v, want nested fixture text", updater.notifications[len(updater.notifications)-1].Update)
	}
}

func TestOpenCodeLateChildToolEmitsTextAndTool(t *testing.T) {
	file, err := os.CreateTemp(t.TempDir(), "opencode-late-tool-*.jsonl")
	if err != nil {
		t.Fatalf("create fixture output: %v", err)
	}
	defer func() { _ = file.Close() }()
	e := &emitter{
		ctx: context.Background(), rawOut: newSerializedACPWriter(file),
		sid: "root", openCodeChildUpdates: true,
	}
	emitOpenCodeLateChildTool(e, openCodeNestedFixture{
		outerID: "ses_e2e_child_explore", innerID: "ses_e2e_child_check",
		outerTitle: "Explore", innerTitle: "Check",
	})
	frames := readOpenCodeFixtureFrames(t, file)
	if len(frames) != 3 {
		t.Fatalf("late child frames = %d, want 3 (text, tool_call, tool_call_update)", len(frames))
	}
	params, _ := frames[0]["params"].(map[string]any)
	update, _ := params["update"].(map[string]any)
	if update["sessionUpdate"] != "agent_message_chunk" {
		t.Fatalf("first late frame = %#v, want agent_message_chunk", update)
	}
}
