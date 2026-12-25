package move

import "testing"

// Session settings reach the recipient's agent, so they need one; a lone
// skip_step_prompt or auto_start false only keeps the entry idle.
// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.3
func TestEntryOptionsRequireRecipient_SessionSettings(t *testing.T) {
	off := false
	for _, tc := range []struct {
		name    string
		options *EntryOptions
		want    bool
	}{
		{name: "model", options: &EntryOptions{Model: "m"}, want: true},
		{name: "profile", options: &EntryOptions{AgentProfileID: "p"}, want: true},
		{name: "plan mode off", options: &EntryOptions{PlanMode: &off}, want: true},
		{name: "auto-start off", options: &EntryOptions{AutoStart: &off}},
		{name: "skip prompt", options: &EntryOptions{SkipStepPrompt: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := EntryOptionsRequireRecipient(tc.options); got != tc.want {
				t.Fatalf("EntryOptionsRequireRecipient = %v, want %v", got, tc.want)
			}
		})
	}
}
