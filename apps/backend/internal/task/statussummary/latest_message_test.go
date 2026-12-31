package statussummary

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

var latestTestTime = time.Date(2026, 12, 30, 9, 0, 0, 123456789, time.UTC)

// @covers AC-TASKS-CARD-LATEST-MESSAGE-001.6
func TestLatestMessagePreviewIsBoundedPlainText(t *testing.T) {
	cases := map[string]struct{ content, want string }{
		"plain":               {"All tests pass.", "All tests pass."},
		"lines are joined":    {"First line.\n\n  Second line.", "First line. Second line."},
		"heading":             {"## Summary\nAll tests pass.", "Summary: All tests pass."},
		"heading with mark":   {"# Done!\nNext step", "Done! Next step"},
		"only a heading":      {"### Finished ###", "Finished"},
		"bullets":             {"Changed:\n- one\n* two\n- [x] three", "Changed: • one • two • three"},
		"starts with bullet":  {"- one\n- two", "one • two"},
		"ordered list":        {"1. first\n2. second", "1. first 2. second"},
		"emphasis":            {"This is **bold**, *soft*, _quiet_ and ~~gone~~.", "This is bold, soft, quiet and gone."},
		"names stay":          {"Use `__init__` and snake_case_name, 2 * 3 * 4.", "Use __init__ and snake_case_name, 2 * 3 * 4."},
		"marks inside code":   {"Run `a **b** _c_` now", "Run a **b** _c_ now"},
		"unclosed backtick":   {"It`s **fine**", "Its fine"},
		"links and images":    {"See [the docs](https://example.com/a) ![chart](x.png)", "See the docs chart"},
		"quote":               {"> > quoted\n> text", "quoted text"},
		"rules and tables":    {"Result\n---\n| a | b |\n|---|:-:|\n| 1 | 2 |", "Result a | b 1 | 2"},
		"html":                {"<details><summary>More</summary>\ntext</details> 1 < 2", "More text 1 < 2"},
		"comment":             {"<!-- hidden\nnote -->Shown", "Shown"},
		"open comment":        {"Shown <!-- hidden", "Shown"},
		"code is left out":    {"Fixed it:\n```go\nfunc main() {}\n```\nAll good.", "Fixed it: All good."},
		"only code":           {"```sh\nmake test\n```", "make test"},
		"system content":      {"<kandev-system>secret rules</kandev-system>Hello", "Hello"},
		"open system content": {"Hello <kandev-system>secret rules", "Hello"},
		"control characters":  {"a\x00b\u202ec\u2066d\te", "a bcd e"},
		"nothing to say":      {" \n---\n\t", ""},
		"other scripts":       {"テストは**成功**しました。", "テストは成功しました。"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := latestMessagePreview(tc.content); got != tc.want {
				t.Fatalf("latestMessagePreview(%q) = %q, want %q", tc.content, got, tc.want)
			}
		})
	}
}

// @covers AC-TASKS-CARD-LATEST-MESSAGE-001.6
func TestLatestMessagePreviewLimits(t *testing.T) {
	words := latestMessagePreview(strings.Repeat("word ", 500))
	if !strings.HasSuffix(words, "word…") || utf8.RuneCountInString(words) > MaxLatestMessagePreviewRunes {
		t.Fatalf("long text cut to %q (%d runes)", words, utf8.RuneCountInString(words))
	}
	wide := latestMessagePreview(strings.Repeat("😀", 5000))
	if utf8.RuneCountInString(wide) != MaxLatestMessagePreviewRunes || len(wide) > MaxLatestMessagePreviewBytes || !utf8.ValidString(wide) {
		t.Fatalf("unbroken wide text has %d runes and %d bytes", utf8.RuneCountInString(wide), len(wide))
	}
	exact := strings.Repeat("a", MaxLatestMessagePreviewRunes)
	if got := latestMessagePreview(exact); got != exact {
		t.Fatalf("text at the limit was cut to %q", got)
	}
	if got := latestMessagePreview("ok " + strings.Repeat("\xff", 100)); got != "ok" {
		t.Fatalf("invalid bytes gave %q", got)
	}
	// Growth after the visible part must not change the preview, or every
	// streamed update of a long answer would be a new summary.
	long := strings.Repeat("steady text ", 100)
	if latestMessagePreview(long) != latestMessagePreview(long+"and more") {
		t.Fatal("preview changed although only later text was added")
	}
}

// @covers AC-TASKS-CARD-LATEST-MESSAGE-001.6
func TestLatestMessagePreviewMasksCredentials(t *testing.T) {
	const secret = "ghp_abcdefghijklmnopqrstuvwxyz0123456789"
	for name, content := range map[string]string{
		"in text":     "The token is " + secret + " as asked",
		"in backtick": "Use `" + secret + "` to log in",
		"only code":   "```\nexport GITHUB_TOKEN=" + secret + "\n```",
		"cut by the source limit": "<!--" + strings.Repeat("x", LatestMessageSourceBytes-30) + "-->" +
			secret,
		"partial token after hidden system text": "<kandev-system>" +
			strings.Repeat("x", LatestMessageSourceBytes-len("<kandev-system>")-len("</kandev-system>")-len(" Visible ")-12) +
			"</kandev-system> Visible ghp_" + strings.Repeat("a", 40),
	} {
		t.Run(name, func(t *testing.T) {
			if got := latestMessagePreview(content); strings.Contains(got, "abcdefgh") || strings.Contains(got, "ghp_") {
				t.Fatalf("preview still holds the token: %q", got)
			}
		})
	}
}

// @covers AC-TASKS-CARD-LATEST-MESSAGE-001.3
func TestLatestMessageFromSourceKeepsOnlyWhatTheAgentTellsTheUser(t *testing.T) {
	cases := map[string]struct {
		author, kind, content string
		metadata              map[string]interface{}
		want                  bool
	}{
		"message":             {messageTypeAgent, "message", "hi", nil, true},
		"content":             {messageTypeAgent, "content", "hi", nil, true},
		"empty type":          {messageTypeAgent, "", "hi", nil, true},
		"question":            {messageTypeAgent, "clarification_request", "Which one?", map[string]interface{}{"question_index": float64(0)}, true},
		"second question":     {messageTypeAgent, "clarification_request", "And then?", map[string]interface{}{"question_index": float64(1)}, false},
		"subagent question":   {messageTypeAgent, "clarification_request", "Which?", map[string]interface{}{"parent_tool_call_id": "t"}, false},
		"user prompt":         {messageTypeUser, "message", "do it", nil, false},
		"permission":          {messageTypeAgent, "permission_request", "Run rm", nil, false},
		"tool call":           {messageTypeAgent, "tool_execute", "ls", nil, false},
		"thinking":            {messageTypeAgent, "thinking", "hmm", nil, false},
		"status":              {messageTypeAgent, "status", "New session started", nil, false},
		"error":               {messageTypeAgent, "error", "failed", nil, false},
		"subagent output":     {messageTypeAgent, "message", "hi", map[string]interface{}{"parent_tool_call_id": "t"}, false},
		"notice with actions": {messageTypeAgent, "message", "retry?", map[string]interface{}{"actions": []interface{}{}}, false},
		"no readable text":    {messageTypeAgent, "message", "---", nil, false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got := LatestMessageFromSource("s", "m", tc.author, tc.kind, tc.content, tc.metadata, latestTestTime)
			if (got != nil) != tc.want {
				t.Fatalf("got %+v, want a preview: %v", got, tc.want)
			}
			if got != nil && !got.CreatedAt.Equal(latestTestTime.Truncate(time.Microsecond)) {
				t.Fatalf("created_at = %v, want microsecond precision", got.CreatedAt)
			}
		})
	}
	if LatestMessageFromSource("", "m", messageTypeAgent, "message", "hi", nil, latestTestTime) != nil ||
		LatestMessageFromSource("s", "", messageTypeAgent, "message", "hi", nil, latestTestTime) != nil ||
		LatestMessageFromSource("s", "m", messageTypeAgent, "message", "hi", nil, time.Time{}) != nil {
		t.Fatal("a message without identity or time gave a preview")
	}
}

// Marks and invisible characters must not carry a credential past the mask.
// @covers AC-TASKS-CARD-LATEST-MESSAGE-001.6
func TestLatestMessagePreviewMasksFormattedCredentials(t *testing.T) {
	const secret = "hunter2secret"
	token := "ghp_" + strings.Repeat("a1B2", 9)
	for name, content := range map[string]string{
		"bold name":              "**password**: " + secret,
		"bold name and colon":    "**Password:** " + secret,
		"bold with underscores":  "__password__: " + secret,
		"star emphasis":          "*password*: " + secret,
		"underscore emphasis":    "_password_: " + secret,
		"struck through":         "~~password~~: " + secret,
		"code name":              "`TOKEN`: " + secret,
		"code value":             "Set the password: `" + secret + "`",
		"code name and value":    "- `password` = `" + secret + "`",
		"link":                   "[password](https://example.com): " + secret,
		"tag":                    "<b>password</b>: " + secret,
		"heading":                "## **password**: " + secret,
		"token split by bold":    "Use " + token[:12] + "**" + token[12:] + "**",
		"token split by a space": "Use " + token[:12] + "\u200b" + token[12:],
		"token split by a turn":  "Use " + token[:12] + "\u202e" + token[12:],
		"name split":             "pass\u200bword: " + secret,
		"after a code block":     "Done.\n```\nls\n```\n**password**: " + secret,
		"only a code block":      "```\npassword=" + secret + "\n```",
	} {
		t.Run(name, func(t *testing.T) {
			got := latestMessagePreview(content)
			visible := strings.NewReplacer("\u200b", "", "\u202e", "", "*", "").Replace(got)
			if got == "" || strings.Contains(visible, secret) || strings.Contains(visible, token[12:]) {
				t.Fatalf("preview of %q = %q", content, got)
			}
		})
	}
}

func TestLatestMessagePreviewKeepsTildeFencesDuringCredentialMasking(t *testing.T) {
	got := latestMessagePreview("Setup is complete.\n~~~text\npassword=hunter2secret\n~~~")
	if got != "Setup is complete." {
		t.Fatalf("preview = %q, want prose without the fenced code", got)
	}
}

// Looking for credentials must not change text that has none.
func TestLatestMessagePreviewKeepsJoinersAndNames(t *testing.T) {
	for content, want := range map[string]string{
		"Family \U0001F468\u200d\U0001F469\u200d\U0001F467 done": "Family \U0001F468\u200d\U0001F469\u200d\U0001F467 done",
		"\u0645\u06cc\u200c\u062e\u0648\u0627\u0647\u0645":       "\u0645\u06cc\u200c\u062e\u0648\u0627\u0647\u0645",
		"Moved it to `__init__.py`":                              "Moved it to __init__.py",
		"## Password\nThe reset works now":                       "Password: The reset works now",
	} {
		if got := latestMessagePreview(content); got != want {
			t.Errorf("preview of %q = %q, want %q", content, got, want)
		}
	}
}

// @covers AC-TASKS-CARD-LATEST-MESSAGE-001.3
func TestSelectLatestMessagePrefersTheSessionThatWaits(t *testing.T) {
	message := func(session, id string, age time.Duration) LatestMessageSummary {
		return LatestMessageSummary{SessionID: session, MessageID: id, CreatedAt: latestTestTime.Add(-age), Preview: id}
	}
	sessions := map[string]SessionLatestMessages{
		"old": {Newest: message("old", "m-old", time.Hour)},
		"new": {Newest: message("new", "m-new", 0)},
		"mid": {Newest: message("mid", "m-mid", time.Minute), Question: message("mid", "m-mid-question", time.Hour)},
	}
	for name, tc := range map[string]struct {
		pending map[string]string
		want    string
	}{
		"newest without a request":                   {nil, "m-new"},
		"waiting session first":                      {map[string]string{"old": pendingClarification}, "m-old"},
		"newest of two waiting":                      {map[string]string{"old": pendingClarification, "mid": pendingPermission}, "m-mid"},
		"waiting session without message":            {map[string]string{"silent": pendingPermission}, "m-new"},
		"question of a session that asks":            {map[string]string{"mid": pendingClarification}, "m-mid-question"},
		"text of a session that asks for permission": {map[string]string{"mid": pendingPermission}, "m-mid"},
	} {
		t.Run(name, func(t *testing.T) {
			// Map order is random, so a few rounds also prove a stable choice.
			for range 20 {
				if got := SelectLatestMessage(sessions, tc.pending); got == nil || got.MessageID != tc.want {
					t.Fatalf("selected %+v, want %s", got, tc.want)
				}
			}
		})
	}
	if SelectLatestMessage(nil, nil) != nil {
		t.Fatal("no messages must select nothing")
	}
}

// The order of the calls must not matter, because events and rows arrive in
// opposite orders.
func TestSessionLatestMessagesObserveInAnyOrder(t *testing.T) {
	question := LatestMessageSummary{SessionID: "s", MessageID: "q", CreatedAt: latestTestTime, Preview: "Which one?"}
	intro := LatestMessageSummary{SessionID: "s", MessageID: "m", CreatedAt: latestTestTime.Add(time.Millisecond), Preview: "I have a question."}
	want := SessionLatestMessages{Newest: intro, Question: question}
	if got := (SessionLatestMessages{}).Observe(question, "clarification_request").Observe(intro, "message"); got != want {
		t.Errorf("oldest first = %+v, want %+v", got, want)
	}
	if got := (SessionLatestMessages{}).Observe(intro, "message").Observe(question, "clarification_request"); got != want {
		t.Errorf("newest first = %+v, want %+v", got, want)
	}
	edited := question
	edited.Preview = "Which of the two?"
	if got := want.Observe(edited, "clarification_request"); got.Question != edited || got.Newest != intro {
		t.Errorf("after an edit = %+v", got)
	}
}

func TestSessionLatestMessagesKeepsNewerEditsWhenEventsArriveOutOfOrder(t *testing.T) {
	createdAt := latestTestTime
	oldEditAt := createdAt.Add(time.Second)
	newEditAt := oldEditAt.Add(time.Second)
	message := func(content string, updatedAt time.Time) LatestMessageSummary {
		return *LatestMessageFromSourceWithUpdatedAt(
			"s", "m", messageTypeAgent, "message", content, nil, createdAt, updatedAt)
	}
	final := message("Final answer", newEditAt)
	old := message("Earlier answer", oldEditAt)
	got := (SessionLatestMessages{}).Observe(final, "message").Observe(old, "message")
	if got.Newest.Preview != final.Preview {
		t.Fatalf("stale update replaced latest text: %+v", got.Newest)
	}
}

func TestLatestMessageIsValidatedAndSemantic(t *testing.T) {
	valid := LatestMessageSummary{SessionID: "s", MessageID: "m", CreatedAt: latestTestTime, Preview: "hi"}
	with := TaskStatusSummary{LatestMessage: &valid}
	if err := with.Validate(); err != nil {
		t.Fatalf("valid preview rejected: %v", err)
	}
	if with.SemanticEqual(TaskStatusSummary{}) {
		t.Fatal("a preview must count as a change")
	}
	for name, change := range map[string]func(*LatestMessageSummary){
		"no session": func(m *LatestMessageSummary) { m.SessionID = "" },
		"no message": func(m *LatestMessageSummary) { m.MessageID = "" },
		"no preview": func(m *LatestMessageSummary) { m.Preview = "" },
		"no time":    func(m *LatestMessageSummary) { m.CreatedAt = time.Time{} },
		"too long":   func(m *LatestMessageSummary) { m.Preview = strings.Repeat("a", MaxLatestMessagePreviewBytes+1) },
	} {
		t.Run(name, func(t *testing.T) {
			broken := valid
			change(&broken)
			if err := (TaskStatusSummary{LatestMessage: &broken}).Validate(); err == nil {
				t.Fatal("invalid preview accepted")
			}
		})
	}
	payload, err := (TaskStatusSummary{}).SemanticJSON()
	if err != nil || strings.Contains(string(payload), "latest_message") {
		t.Fatalf("a summary without a preview must not mention it: %s %v", payload, err)
	}
}
