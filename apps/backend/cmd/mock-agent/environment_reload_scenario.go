package main

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"sync"

	acp "github.com/coder/acp-go-sdk"
)

// mockSessionLoadDisabled lets an agent profile model a provider that cannot
// restore a conversation.
func mockSessionLoadDisabled() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv("E2E_MOCK_AGENT_NO_SESSION_LOAD")), "true")
}

// loadedSessions holds the ACP sessions this process restored through session/load.
var loadedSessions sync.Map

func markSessionLoaded(sid acp.SessionId) { loadedSessions.Store(sid, true) }

// scenarioEnvironmentProbe reports each named variable as a short digest or as
// missing, so E2E can compare values without rendering them.
func scenarioEnvironmentProbe(e *emitter) {
	e.text(environmentProbeText(strings.Fields(e.scenarioArgs), os.LookupEnv))
}

func environmentProbeText(keys []string, lookup func(string) (string, bool)) string {
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		value, present := lookup(key)
		if !present {
			parts = append(parts, key+" missing")
			continue
		}
		sum := sha256.Sum256([]byte(value))
		parts = append(parts, key+" sha256:"+hex.EncodeToString(sum[:])[:12])
	}
	return "env-probe " + strings.Join(parts, "; ")
}

// scenarioHistoryMark records a marker for this ACP session outside the agent
// process, so a later process that loads the same session can echo it.
func scenarioHistoryMark(e *emitter) {
	mark := strings.TrimSpace(e.scenarioArgs)
	if err := appendHistoryMark(historyDir(), e.sid, mark); err != nil {
		e.text("history-mark failed: " + err.Error())
		return
	}
	e.text("history-mark " + mark)
}

// scenarioHistoryEcho reports whether this process restored the session and
// which markers the session recorded before.
func scenarioHistoryEcho(e *emitter) {
	_, restored := loadedSessions.Load(e.sid)
	e.text(historyEchoText(restored, readHistoryMarks(historyDir(), e.sid)))
}

func historyEchoText(restored bool, marks []string) string {
	state := "restored=no"
	if restored {
		state = "restored=yes"
	}
	return "history-echo " + state + " marks=" + strings.Join(marks, ",")
}

func historyDir() string { return filepath.Join(os.TempDir(), "kandev-mock-agent-history") }

func historyFile(dir string, sid acp.SessionId) string {
	sum := sha256.Sum256([]byte(sid))
	return filepath.Join(dir, hex.EncodeToString(sum[:])[:16])
}

func appendHistoryMark(dir string, sid acp.SessionId, mark string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	file, err := os.OpenFile(historyFile(dir, sid), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, writeErr := file.WriteString(mark + "\n")
	closeErr := file.Close()
	if writeErr != nil {
		return writeErr
	}
	return closeErr
}

func readHistoryMarks(dir string, sid acp.SessionId) []string {
	content, err := os.ReadFile(historyFile(dir, sid))
	if err != nil {
		return nil
	}
	return strings.Fields(string(content))
}
