package sshtransport

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMigrationNormalizesExplicitNoJump(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(home, ".ssh")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	const config = "Host migration-bastion\n HostName bastion.invalid\n User jump\n ProxyJump none\n"
	if err := os.WriteFile(filepath.Join(dir, "config"), []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	for _, jump := range []string{"none", "migration-bastion"} {
		t.Run(jump, func(t *testing.T) {
			target, bastion, err := ResolveMigrationTargets(SSHConnConfig{
				Host: "destination.invalid", User: "fixture", IdentitySource: SSHIdentitySourceAgent, ProxyJump: jump,
			})
			if err != nil {
				t.Fatal(err)
			}
			if jump == "none" {
				if target.ProxyJump != "" || bastion != nil {
					t.Fatalf("expected a direct route: %v %v", target, bastion)
				}
			} else if bastion == nil || bastion.Host != "bastion.invalid" || bastion.ProxyJump != "" {
				t.Fatalf("expected one bastion hop: %v", bastion)
			}
		})
	}
}
