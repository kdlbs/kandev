package authmode

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

func TestResolveExecutorProfileAuthMode(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		input   Input
		want    Mode
		wantErr bool
	}{
		{
			name:  "ssh without managed intent defaults to executor",
			input: Input{ExecutorType: string(models.ExecutorTypeSSH)},
			want:  Executor,
		},
		{
			name: "ssh with profile managed intent defaults to managed",
			input: Input{
				ExecutorType: string(models.ExecutorTypeSSH), AgentProfileManagedIntent: true,
			},
			want: Managed,
		},
		{
			name:  "sprites without managed intent defaults to managed",
			input: Input{ExecutorType: string(models.ExecutorTypeSprites)},
			want:  Managed,
		},
		{
			name:  "local docker defaults to managed",
			input: Input{ExecutorType: string(models.ExecutorTypeLocalDocker)},
			want:  Managed,
		},
		{
			name:  "remote docker defaults to managed",
			input: Input{ExecutorType: string(models.ExecutorTypeRemoteDocker)},
			want:  Managed,
		},
		{
			name:  "kubernetes defaults to managed",
			input: Input{ExecutorType: string(models.ExecutorTypeKubernetes)},
			want:  Managed,
		},
		{
			name: "selected credential file selects managed on ssh",
			input: Input{
				ExecutorType: string(models.ExecutorTypeSSH),
				Config:       map[string]string{"remote_credentials": `["agent:claude-acp:files:0"]`},
			},
			want: Managed,
		},
		{
			name: "selected method secret selects managed on ssh",
			input: Input{
				ExecutorType: string(models.ExecutorTypeSSH),
				Config:       map[string]string{"remote_auth_secrets": `{"agent:claude-acp:env:ANTHROPIC_API_KEY":"secret-1"}`},
			},
			want: Managed,
		},
		{
			name: "empty selections stay absent on ssh",
			input: Input{
				ExecutorType: string(models.ExecutorTypeSSH),
				Config: map[string]string{
					"remote_credentials":  `[]`,
					"remote_auth_secrets": `{"gh_cli_env":""}`,
				},
			},
			want: Executor,
		},
		{
			name: "null selections stay absent on ssh",
			input: Input{
				ExecutorType: string(models.ExecutorTypeSSH),
				Config: map[string]string{
					"remote_credentials":  `null`,
					"remote_auth_secrets": `null`,
				},
			},
			want: Executor,
		},
		{
			name: "agent provider environment selects managed on ssh",
			input: Input{
				ExecutorType:             string(models.ExecutorTypeSSH),
				AgentDeclaresProviderEnv: true,
			},
			want: Managed,
		},
		{
			name: "explicit executor wins over managed intent",
			input: Input{
				ExecutorType: string(models.ExecutorTypeSprites),
				Config: map[string]string{
					ConfigKey:             "executor",
					"remote_credentials":  `["agent:claude-acp:files:0"]`,
					"remote_auth_secrets": `{"agent:claude-acp:env:ANTHROPIC_API_KEY":"secret-1"}`,
				},
			},
			want: Executor,
		},
		{
			name: "explicit managed wins on ssh",
			input: Input{
				ExecutorType: string(models.ExecutorTypeSSH),
				Config:       map[string]string{ConfigKey: "managed"},
			},
			want: Managed,
		},
		{
			name:    "unknown explicit mode fails",
			input:   Input{ExecutorType: string(models.ExecutorTypeSSH), Config: map[string]string{ConfigKey: "MANAGED"}},
			wantErr: true,
		},
		{
			name:    "padded explicit mode fails",
			input:   Input{ExecutorType: string(models.ExecutorTypeSSH), Config: map[string]string{ConfigKey: " managed"}},
			wantErr: true,
		},
		{
			name:    "blank explicit mode fails",
			input:   Input{ExecutorType: string(models.ExecutorTypeSSH), Config: map[string]string{ConfigKey: ""}},
			wantErr: true,
		},
		{
			name: "github cli file selection does not select managed on ssh",
			input: Input{
				ExecutorType: string(models.ExecutorTypeSSH),
				Config:       map[string]string{"remote_credentials": `["gh_cli_token"]`},
			},
			want: Executor,
		},
		{
			name: "github cli secret selection does not select managed on ssh",
			input: Input{
				ExecutorType: string(models.ExecutorTypeSSH),
				Config:       map[string]string{"remote_auth_secrets": `{"gh_cli_env":"secret-1"}`},
			},
			want: Executor,
		},
		{
			name: "null secret binding stays absent on ssh",
			input: Input{
				ExecutorType: string(models.ExecutorTypeSSH),
				Config:       map[string]string{"remote_auth_secrets": `{"agent:claude-code:env:ANTHROPIC_API_KEY":null}`},
			},
			want: Executor,
		},
		{
			name: "malformed credential files fail before the ssh default",
			input: Input{
				ExecutorType: string(models.ExecutorTypeSSH),
				Config:       map[string]string{"remote_credentials": `not-json`},
			},
			wantErr: true,
		},
		{
			name: "malformed auth secrets fail before the ssh default",
			input: Input{
				ExecutorType: string(models.ExecutorTypeSSH),
				Config:       map[string]string{"remote_auth_secrets": `[1,2,3]`},
			},
			wantErr: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := Resolve(tc.input)
			if tc.wantErr {
				require.Error(t, err)
				require.True(t, errors.Is(err, ErrInvalidMode))
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.want, got)
		})
	}
}

func TestResolveDetailsReportsExplicitSelection(t *testing.T) {
	t.Parallel()

	mode, explicit, err := ResolveDetails(Input{ExecutorType: "sprites"})
	require.NoError(t, err)
	require.Equal(t, Managed, mode)
	require.False(t, explicit)

	mode, explicit, err = ResolveDetails(Input{
		ExecutorType: "sprites",
		Config:       map[string]string{ConfigKey: "managed"},
	})
	require.NoError(t, err)
	require.Equal(t, Managed, mode)
	require.True(t, explicit)
}
