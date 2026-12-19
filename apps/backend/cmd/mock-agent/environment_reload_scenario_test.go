package main

import (
	"strings"
	"testing"

	acp "github.com/coder/acp-go-sdk"
)

func TestEnvironmentProbeTextNeverShowsValues(t *testing.T) {
	env := map[string]string{"FIRST": "first-value", "SECOND": "second-value"}
	lookup := func(key string) (string, bool) { value, ok := env[key]; return value, ok }

	got := environmentProbeText([]string{"FIRST", "SECOND", "GONE"}, lookup)
	if strings.Contains(got, "first-value") || strings.Contains(got, "second-value") {
		t.Fatalf("probe leaked a value: %q", got)
	}
	parts := strings.Split(strings.TrimPrefix(got, "env-probe "), "; ")
	if len(parts) != 3 || parts[0] == strings.Replace(parts[1], "SECOND", "FIRST", 1) || parts[2] != "GONE missing" {
		t.Fatalf("probe = %q", got)
	}
}

func TestHistoryMarksSurviveAcrossProcessesPerSession(t *testing.T) {
	dir := t.TempDir()
	sid := acp.SessionId("session-a")
	for _, mark := range []string{"before-1", "before-2"} {
		if err := appendHistoryMark(dir, sid, mark); err != nil {
			t.Fatal(err)
		}
	}
	if got := historyEchoText(true, readHistoryMarks(dir, sid)); got != "history-echo restored=yes marks=before-1,before-2" {
		t.Fatalf("echo = %q", got)
	}
	if got := historyEchoText(false, readHistoryMarks(dir, "session-b")); got != "history-echo restored=no marks=" {
		t.Fatalf("other session echo = %q", got)
	}
}
