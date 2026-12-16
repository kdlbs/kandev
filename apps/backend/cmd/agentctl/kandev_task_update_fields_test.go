package main

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestTaskUpdatePropertyCommands(t *testing.T) {
	got := setupMockTransport(t, http.StatusOK, `{"ok":true}`)
	t.Setenv("KANDEV_API_URL", "http://kandev.test")
	t.Setenv("KANDEV_API_KEY", "test-key")
	t.Setenv("KANDEV_TASK_ID", "card")
	if code := runKandevCLI([]string{"task", "update", "--title", "Playable", "--parent", ""}); code != 0 {
		t.Fatal(code)
	}
	var fields map[string]string
	if err := json.Unmarshal([]byte(got.Body), &fields); err != nil {
		t.Fatal(err)
	}
	parent, supplied := fields["parent"]
	if got.Method != "PATCH" || got.Path != "/api/v1/office/runtime/tasks/card" || fields["title"] != "Playable" || !supplied || parent != "" {
		t.Fatalf("unexpected request %s %s %v", got.Method, got.Path, fields)
	}
}
