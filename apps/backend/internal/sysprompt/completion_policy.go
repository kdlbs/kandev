package sysprompt

import (
	"encoding/json"
	"strings"
	"unicode/utf8"
)

type CompletionPolicy struct {
	Step, Destination, Mode, Restriction, Note string
	Events, Conditions                         []string
}

func policyLabel(name string) string {
	if utf8.RuneCountInString(name) > 100 {
		name = string([]rune(name)[:100]) + "…"
	}
	data, _ := json.Marshal(name)
	return string(data)
}

// questionWaitGuidance ends the user-question barrier on the user's next message.
const questionWaitGuidance = " A new user message ends any wait for an unanswered question: " +
	"act on it, or ask again if you still need the answer, and reply in this turn. " +
	"It is not an answer or approval. Messages from other agents do not end the wait."

// CompletionContext is added only to the outbound prompt, after routing.
func CompletionContext(p CompletionPolicy) string {
	text := "Follow the user's request regardless of the current step. This guidance replaces earlier generated workflow progression rules only." + questionWaitGuidance
	if p.Step != "" {
		text += " Step " + policyLabel(p.Step) + "."
	}
	if p.Destination != "" {
		text += " Configured destination " + policyLabel(p.Destination) + "."
	}
	if len(p.Events) > 0 {
		text += " Movement events include " + strings.Join(p.Events, ", ") + "."
	}
	if len(p.Conditions) > 0 {
		text += " Movement also requires " + strings.Join(p.Conditions, ", ") + "."
	}
	if p.Note != "" {
		text += " " + p.Note
	}
	switch p.Mode {
	case "signal":
		text += " Explicit agent signal."
		if p.Restriction == "" {
			return Wrap(text + "\n" + stepCompleteSection)
		}
		text += " " + p.Restriction + " Do not call step_complete_kandev."
	case "automatic":
		text += " Automatic transition evaluation."
	case "manual":
		text += " Manual progression. The user controls step changes."
	case "event":
		text += " Event-driven progression."
	case "final":
		text += " Final step. No onward move is configured."
	default:
		text += " Completion policy unavailable."
	}
	return Wrap(text + " Do not call step_complete_kandev.")
}
