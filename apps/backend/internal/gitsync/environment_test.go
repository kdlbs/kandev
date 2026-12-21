package gitsync

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kandev/kandev/internal/reposync"
)

// envValue returns the last value assigned to key in an env slice, mirroring
// how the operating system resolves duplicate assignments.
func envValue(env []string, key string) string {
	value := ""
	prefix := key + "="
	for _, entry := range env {
		if strings.HasPrefix(entry, prefix) {
			value = strings.TrimPrefix(entry, prefix)
		}
	}
	return value
}

func TestCleanSyncEnvironmentStripsHostIdentityVars(t *testing.T) {
	t.Setenv("GIT_SSH", "/usr/bin/fake-ssh")
	t.Setenv("GIT_SSH_COMMAND", "fake-ssh -i /tmp/key")
	t.Setenv("SSH_ASKPASS", "/usr/bin/fake-askpass")
	t.Setenv("GIT_ASKPASS", "/usr/bin/fake-askpass")
	t.Setenv("GIT_CONFIG", "/tmp/ambient-config")
	t.Setenv("GIT_CONFIG_COUNT", "2")
	t.Setenv("GIT_CONFIG_KEY_0", "credential.helper")
	t.Setenv("GIT_CONFIG_VALUE_0", "/tmp/evil-helper")
	t.Setenv("GIT_CONFIG_GLOBAL", "/tmp/evil-config")
	t.Setenv("GIT_CONFIG_PARAMETERS", "'credential.helper=/tmp/evil'")
	t.Setenv("SSH_AUTH_SOCK", "/tmp/kandev-agent.sock")

	env := cleanSyncEnvironment()

	assert.Empty(t, envValue(env, "GIT_SSH"))
	assert.Empty(t, envValue(env, "GIT_SSH_COMMAND"))
	assert.Empty(t, envValue(env, "SSH_ASKPASS"))
	assert.Empty(t, envValue(env, "GIT_ASKPASS"))
	assert.Empty(t, envValue(env, "GIT_CONFIG"))
	assert.Empty(t, envValue(env, "GIT_CONFIG_COUNT"))
	assert.Empty(t, envValue(env, "GIT_CONFIG_KEY_0"))
	assert.Empty(t, envValue(env, "GIT_CONFIG_VALUE_0"))
	assert.Empty(t, envValue(env, "GIT_CONFIG_PARAMETERS"))
	assert.Equal(t, os.DevNull, envValue(env, "GIT_CONFIG_GLOBAL"))
	// The host SSH identity stays usable: the agent socket is kept and the
	// default ssh binary (subproc policy) authenticates with host keys.
	assert.Equal(t, "/tmp/kandev-agent.sock", envValue(env, "SSH_AUTH_SOCK"))
	assert.Equal(t, "0", envValue(env, "GIT_TERMINAL_PROMPT"))
	assert.Equal(t, "1", envValue(env, "GIT_CONFIG_NOSYSTEM"))
}

func TestGitEnvironmentInjectsCredentialHelper(t *testing.T) {
	cred := &Credential{Username: "fixture", Token: "fixture-token"}
	env := gitEnvironment(cred)

	assert.Equal(t, "1", envValue(env, "GIT_CONFIG_COUNT"))
	assert.Equal(t, "credential.helper", envValue(env, "GIT_CONFIG_KEY_0"))
	helper := envValue(env, "GIT_CONFIG_VALUE_0")
	assert.True(t, strings.HasPrefix(helper, "!"), "helper must be an inline shell command")
	// The helper string is static: the token travels in its own env entry,
	// never inside the helper command itself.
	assert.NotContains(t, helper, "fixture-token")
	assert.Contains(t, helper, gitCredentialTokenEnv)
	assert.Equal(t, "fixture", envValue(env, gitCredentialUserEnv))
	assert.Equal(t, "fixture-token", envValue(env, gitCredentialTokenEnv))
}

func TestGitEnvironmentOmitsCredentialForSSH(t *testing.T) {
	client := NewClient(t.TempDir())
	var called bool
	client.SetCredentialLookup(func(context.Context, reposync.Source) (Credential, bool) {
		called = true
		return Credential{Username: "fixture", Token: "fixture-token"}, true
	})

	cred := client.credentialFor(context.Background(), reposync.Source{RepoURL: "ssh://git@example.com/repo.git"})
	assert.Nil(t, cred)
	assert.False(t, called, "SSH sources must never consult the HTTPS credential lookup")
	cred = client.credentialFor(context.Background(), reposync.Source{RepoURL: "git@example.com:repo.git"})
	assert.Nil(t, cred)
	assert.False(t, called)

	env := gitEnvironment(cred)
	assert.Empty(t, envValue(env, "GIT_CONFIG_COUNT"))
	assert.Empty(t, envValue(env, gitCredentialTokenEnv))
}

func TestGitEnvironmentRejectsMalformedCredential(t *testing.T) {
	env := gitEnvironment(&Credential{Username: "user\r\nX-Evil: 1", Token: "token"})
	assert.Empty(t, envValue(env, "GIT_CONFIG_COUNT"))
	assert.Empty(t, envValue(env, gitCredentialTokenEnv))

	env = gitEnvironment(&Credential{})
	assert.Empty(t, envValue(env, "GIT_CONFIG_COUNT"))
}

func TestCredentialForHTTPSConsultsLookup(t *testing.T) {
	client := NewClient(t.TempDir())
	client.SetCredentialLookup(func(_ context.Context, src reposync.Source) (Credential, bool) {
		if src.RepoURL != "https://example.com/r.git" {
			t.Errorf("lookup called for unexpected URL %q", src.RepoURL)
		}
		return Credential{Username: "fixture", Token: "fixture-token"}, true
	})
	cred := client.credentialFor(context.Background(), reposync.Source{RepoURL: "https://example.com/r.git"})
	if cred == nil {
		t.Fatal("credential for HTTPS source is nil")
	}
	if cred.Username != "fixture" || cred.Token != "fixture-token" {
		t.Fatalf("credential = %+v", *cred)
	}
}
