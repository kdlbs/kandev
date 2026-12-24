package main

import (
	"strconv"
	"strings"
	"time"

	acp "github.com/coder/acp-go-sdk"
)

// executeContextWindow emits one native ACP usage_update. Script format:
// e2e:context_window(<used>, <size>). The ordered trace records the peer-side
// sample so E2E tests can compare browser state with the event source.
func executeContextWindow(e *emitter, line string) {
	used, size, ok := parseContextWindowArgs(line)
	if !ok {
		e.text("Script error: context_window requires used and size integers")
		return
	}
	_ = e.conn.SessionUpdate(e.ctx, acp.SessionNotification{
		SessionId: e.sid,
		Update: acp.SessionUpdate{UsageUpdate: &acp.SessionUsageUpdate{
			Used: used,
			Size: size,
		}},
	})
	traceACP("context_window", string(e.sid), map[string]string{
		"used": strconv.Itoa(used),
		"size": strconv.Itoa(size),
		"at":   time.Now().UTC().Format(time.RFC3339Nano),
	})
}

func parseContextWindowArgs(line string) (int, int, bool) {
	inner := extractParenContent(line, "e2e:context_window(")
	parts := strings.Split(inner, ",")
	if len(parts) != 2 {
		return 0, 0, false
	}
	used, err := strconv.Atoi(strings.TrimSpace(parts[0]))
	if err != nil {
		return 0, 0, false
	}
	size, err := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err != nil {
		return 0, 0, false
	}
	return used, size, true
}
