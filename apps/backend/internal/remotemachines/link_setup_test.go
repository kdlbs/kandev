package remotemachines

import (
	"os/exec"
	"strings"
	"testing"
)

// @covers AC-EXECUTORS-MACHINE-ENROLL-001.2 AC-EXECUTORS-MACHINE-ENROLL-002.5
func TestLinkSetupCommandsQuoteTheAddress(t *testing.T) {
	env := newTestEnv(t, openSQLiteStore(t))
	req := validCreate()
	req.Address = "https://kandev.example.com/a&b;c'd"
	created, err := env.svc.CreateLink(adminCtx(), req)
	if err != nil {
		t.Fatal(err)
	}
	setup := created.Link.Setup
	if setup == nil {
		t.Fatal("an active link must carry its setup commands")
	}
	want := created.Link.PairingURL + "/m/" + created.Link.Code
	stub := `curl() { printf '%s\n' "$@"; }; sh() { cat; }; agentctl() { printf '%s\n' "$@"; }; `
	for _, command := range []string{setup.Command, strings.TrimPrefix(setup.ConnectCommand, "./")} {
		out, err := exec.Command("sh", "-c", stub+command).Output()
		if err != nil {
			t.Fatalf("%q: %v", command, err)
		}
		args := strings.Split(strings.TrimSpace(string(out)), "\n")
		if args[len(args)-1] != want {
			t.Fatalf("%q passed %q, want the link URL %q as one argument", command, args, want)
		}
	}
	if strings.Contains(setup.Command, created.Secret) || strings.Contains(setup.ConnectCommand, created.Secret) {
		t.Fatal("setup commands must not contain the secret")
	}
}

// @covers AC-EXECUTORS-MACHINE-ENROLL-002.5
func TestListOffersSetupOnlyForActiveLinks(t *testing.T) {
	env := newTestEnv(t, openSQLiteStore(t))
	helperDir := t.TempDir()
	writeFakeHelper(t, helperDir, "linux/amd64")
	env.svc.SetHelperCatalog(NewHelperCatalog(fakeHelperSource{dir: helperDir}))
	open := mustCreateLink(t, env)
	closed := mustCreateLink(t, env)
	if _, err := env.svc.CloseLink(adminCtx(), closed.Link.ID); err != nil {
		t.Fatal(err)
	}
	overview, err := env.svc.List(adminCtx())
	if err != nil {
		t.Fatal(err)
	}
	for _, link := range overview.Links {
		switch link.ID {
		case open.Link.ID:
			if link.Setup == nil || len(link.Setup.Helpers) != 1 || link.Setup.Helpers[0].SHA256 == "" {
				t.Fatalf("active link setup = %+v, want a helper download with its digest", link.Setup)
			}
		case closed.Link.ID:
			if link.Setup != nil {
				t.Fatalf("closed link offers setup: %+v", link.Setup)
			}
		}
	}
}
