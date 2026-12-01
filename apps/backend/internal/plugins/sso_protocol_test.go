package plugins

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/auth"
	"github.com/kdlbs/kandev/pluginsdk"
)

func TestSSOAdapterResponseOnlyInterpretsItsPhaseContract(t *testing.T) {
	const location = "https://idp.example.test/authorize"
	redirect := &pluginsdk.WebhookResponse{Status: http.StatusFound, Headers: map[string]string{"Location": location}}
	result, err := decodeSSOAdapterResponse(redirect, false)
	require.NoError(t, err)
	require.Equal(t, location, result.Location)
	_, err = decodeSSOAdapterResponse(redirect, true)
	require.ErrorIs(t, err, ErrSSOAdapterProtocol)

	assertion := &pluginsdk.WebhookResponse{Status: http.StatusOK, Headers: map[string]string{authLoginHeader: "assertion"}}
	result, err = decodeSSOAdapterResponse(assertion, true)
	require.NoError(t, err)
	require.Equal(t, []byte("assertion"), result.Assertion)
	_, err = decodeSSOAdapterResponse(assertion, false)
	require.ErrorIs(t, err, ErrSSOAdapterProtocol)

	for _, headers := range []map[string]string{
		{authLoginHeader: "a", "x-kandev-auth-login": "b"},
		{authLoginHeader: "a", authResultHeader: "expired"},
		{authResultHeader: "failed"},
		{},
	} {
		_, err := decodeSSOAdapterResponse(&pluginsdk.WebhookResponse{Status: http.StatusOK, Headers: headers}, true)
		require.ErrorIs(t, err, ErrSSOAdapterProtocol)
	}
	result, err = decodeSSOAdapterResponse(&pluginsdk.WebhookResponse{
		Status: http.StatusConflict, Headers: map[string]string{authResultHeader: "expired", "Set-Cookie": "not-relayed=true"},
	}, true)
	require.NoError(t, err)
	require.Equal(t, auth.SSOExpired, result.Failure)
	require.Empty(t, result.Location)
	require.Empty(t, result.Assertion)
}
