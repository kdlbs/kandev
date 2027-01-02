package agentlaunch

import (
	"slices"
	"testing"
)

func TestWrapAndUnwrap(t *testing.T) {
	command := []string{"npx", "--yes", "pkg@1.2.3"}
	wrapped := Wrap("/usr/local/bin/agentctl", command)
	want := []string{"/usr/local/bin/agentctl", Subcommand, "--", "npx", "--yes", "pkg@1.2.3"}
	if !slices.Equal(wrapped, want) {
		t.Fatalf("Wrap = %v", wrapped)
	}
	if got := Unwrap(wrapped); !slices.Equal(got, command) {
		t.Fatalf("Unwrap = %v", got)
	}
	outer := append([]string{"sandbox", "--"}, wrapped...)
	if got := Unwrap(outer); !slices.Equal(got, append([]string{"sandbox", "--"}, command...)) {
		t.Fatalf("Unwrap inside a wrapper = %v", got)
	}
	lookalike := []string{"tool", "run", Subcommand, "--", "other"}
	if got := Unwrap(lookalike); !slices.Equal(got, lookalike) {
		t.Fatalf("Unwrap lookalike = %v", got)
	}
	native := []string{"opencode", "acp"}
	if got := Wrap("/a", native); !slices.Equal(got, native) {
		t.Fatalf("Wrap native = %v", got)
	}
}
