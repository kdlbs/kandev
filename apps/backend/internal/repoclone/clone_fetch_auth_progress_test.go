package repoclone

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/common/logger"
)

func TestExistingCheckoutFetchReportsStableAuthenticationFailure(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell Git fixture")
	}
	dir := t.TempDir()
	localePath := filepath.Join(dir, "locale")
	git := `#!/bin/sh
printf '%s' "$LC_ALL" > "$GIT_LOCALE_RECORD"
printf 'fatal: Authentication failed for private-output\n' >&2
exit 1
`
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte(git), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LC_ALL", "fr_FR.UTF-8")
	t.Setenv("GIT_LOCALE_RECORD", localePath)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	var events []Progress
	cloner := NewCloner(Config{BasePath: dir}, ProtocolHTTPS, "", logger.Default())
	cloner.fetch(WithProgress(t.Context(), func(event Progress) {
		events = append(events, event)
	}), filepath.Join(dir, "existing"), nil)

	if len(events) != 2 || events[0].Kind != "repository_fetch" || events[0].Done {
		t.Fatalf("fetch progress start = %+v", events)
	}
	terminal := events[1]
	if terminal.Kind != "repository_fetch" || !terminal.Done || !terminal.Failed ||
		!terminal.AuthFailed || terminal.FailureCode != "authentication" {
		t.Fatalf("fetch authentication result = %+v", terminal)
	}
	locale, err := os.ReadFile(localePath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(locale)) != "C" {
		t.Fatalf("fetch locale = %q, want C", locale)
	}
	if strings.Contains(fmt.Sprintf("%+v", terminal), "private-output") {
		t.Fatal("authentication diagnostics leaked into progress")
	}
}
