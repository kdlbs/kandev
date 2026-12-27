package websocket

import (
	"slices"
	"testing"
)

// A new local terminal drops keys a reload removed, unless the terminal's own
// environment sets the key again.
func TestRemovedKeysNotInKeepsKeysTheShellSetsAgain(t *testing.T) {
	removed := []string{"OLD_FLAG", "SHELL", "API_TOKEN"}
	got := removedKeysNotIn(removed, map[string]string{"SHELL": "/bin/zsh"})
	if !slices.Equal(got, []string{"OLD_FLAG", "API_TOKEN"}) {
		t.Fatalf("strip keys = %v, want OLD_FLAG and API_TOKEN", got)
	}
	if got := removedKeysNotIn(nil, map[string]string{"SHELL": "/bin/zsh"}); len(got) != 0 {
		t.Fatalf("strip keys without removals = %v, want none", got)
	}
}
