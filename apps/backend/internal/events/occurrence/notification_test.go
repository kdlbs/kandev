package occurrence

import "testing"

func TestClarificationNotification(t *testing.T) {
	tests := []struct {
		name string
		data map[string]interface{}
		want bool
	}{
		{
			name: "agent question",
			data: map[string]interface{}{
				"type": "clarification_request", "requests_input": true, "author_type": "agent",
				"task_id": "task-1", "session_id": "session-1",
				"metadata": map[string]interface{}{"pending_id": "pending-1"},
			},
			want: true,
		},
		{
			name: "user message",
			data: map[string]interface{}{
				"type": "clarification_request", "requests_input": true, "author_type": "user",
				"task_id": "task-1", "session_id": "session-1",
				"metadata": map[string]interface{}{"pending_id": "pending-1"},
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, _, _, ok := ClarificationNotification(test.data)
			if ok != test.want {
				t.Fatalf("eligible = %t, want %t", ok, test.want)
			}
		})
	}
}

func TestPermissionNotification(t *testing.T) {
	tests := []struct {
		name string
		data map[string]interface{}
		want bool
	}{
		{name: "human request", data: map[string]interface{}{"task_id": "t", "session_id": "s", "pending_id": "p"}, want: true},
		{name: "auto approved", data: map[string]interface{}{"task_id": "t", "session_id": "s", "pending_id": "p", "auto_approved_option_id": "allow"}},
		{name: "auto approval pending", data: map[string]interface{}{"task_id": "t", "session_id": "s", "pending_id": "p", "auto_approval_pending": true}},
		{name: "missing session", data: map[string]interface{}{"task_id": "t", "pending_id": "p"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, _, _, ok := PermissionNotification(test.data)
			if ok != test.want {
				t.Fatalf("eligible = %t, want %t", ok, test.want)
			}
		})
	}
}
