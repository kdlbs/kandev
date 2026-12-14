package backendapp

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	brokerllm "github.com/kdlbs/kandev/apps/backend/internal/agent/llmproxy"
	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
)

func TestMapLLMProxyCredentialError(t *testing.T) {
	t.Parallel()

	for _, err := range []error{
		secrets.ErrLLMProxyHandlesRequireAuth,
		secrets.ErrLLMProxyCredentialAuthRequired,
		secrets.ErrForbidden,
		secrets.ErrNotFound,
		secrets.ErrWorkspaceAccessDenied,
		secrets.ErrOrgSecretNotPermitted,
	} {
		require.ErrorIs(t, mapLLMProxyCredentialError(err), brokerllm.ErrAuthRequired)
	}
	require.ErrorIs(t,
		mapLLMProxyCredentialError(secrets.ErrLLMProxyCredentialUnavailable),
		brokerllm.ErrUnavailable)
	require.ErrorIs(t,
		mapLLMProxyCredentialError(fmt.Errorf("lookup: %w", errors.New("database down"))),
		brokerllm.ErrUnavailable)
	require.NoError(t, mapLLMProxyCredentialError(nil))
}
