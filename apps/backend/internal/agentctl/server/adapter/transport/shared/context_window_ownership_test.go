package shared

import "testing"

func TestContextWindowOwnershipNotifiesTurnAndNativeChanges(t *testing.T) {
	owner := NewContextWindowOwnership()
	notifications := 0
	owner.SetObserver(func() { notifications++ })
	owner.BindSession("session-1")
	if notifications != 0 {
		t.Fatalf("bind notifications = %d, want 0 before a turn binds", notifications)
	}
	token := owner.BeginTurn("session-1", "7")
	if token == 0 || notifications != 1 {
		t.Fatalf("begin turn token=%d notifications=%d, want nonzero and 1", token, notifications)
	}
	owner.MarkNativeReading("session-1", "7")
	owner.MarkNativeReading("session-1", "7")
	if notifications != 2 {
		t.Fatalf("native notifications = %d, want one state change", notifications)
	}
	owner.EndTurnForPrompt("session-1", "7")
	if notifications != 3 {
		t.Fatalf("terminal notifications = %d, want 3", notifications)
	}
	if _, ok := owner.Binding(); ok {
		t.Fatal("terminal release left a context binding active")
	}
}
