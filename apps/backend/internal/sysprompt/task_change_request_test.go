package sysprompt

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRegistrationGuidance(t *testing.T) {
	without := FormatKandevContextWithOptions("task", "session", KandevContextOptions{})
	require.NotContains(t, without, "TASK CHANGE REQUESTS:")
	require.NotContains(t, without, "manage_task_change_request_kandev")

	with := FormatKandevContextWithOptions("task", "session", KandevContextOptions{
		IncludeTaskChangeRequestGuidance: true,
	})
	for _, expected := range []string{
		"TASK CHANGE REQUESTS:",
		"get_task_change_requests_kandev",
		"manage_task_change_request_kandev",
		`operation="link"`,
		`association_mode="observation"`,
		"individually",
		"Ignore links that are only background context",
		"reconcile",
		"before reporting completion",
		"incomplete registration",
		"without blocking pull request creation",
		"never claim a missing link succeeded",
	} {
		require.Contains(t, with, expected)
	}
	require.NotContains(t, FormatOfficeContext("task", "session"), "TASK CHANGE REQUESTS:")
}
