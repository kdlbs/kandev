package auth

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBrowserDeliveryProtectsReadbackAndCurrentSlot(t *testing.T) {
	const origin = "https://app.example.test:8443"
	f := newServiceFixture(t, true)
	svc := f.svc
	user, _, err := svc.Setup(t.Context(), "operator@example.test", "operatorPassword123", "Operator", "", "")
	require.NoError(t, err)
	delivery, err := NewBrowserDelivery(svc, []byte(strings.Repeat("k", 32)), origin)
	require.NoError(t, err)
	secret := base64.RawURLEncoding.EncodeToString([]byte(strings.Repeat("a", 32)))
	other := base64.RawURLEncoding.EncodeToString([]byte(strings.Repeat("b", 32)))
	request := func(cookies ...*http.Cookie) *http.Request {
		r := httptest.NewRequest(http.MethodPost, origin, nil)
		for _, cookie := range cookies {
			r.Header.Add("Cookie", cookie.Name+"="+cookie.Value)
		}
		return r
	}
	binding, err := delivery.BeginBinding(request(), secret)
	require.NoError(t, err)
	require.True(t, binding.Secure && binding.HttpOnly && binding.MaxAge > 0)
	admission, err := delivery.AdmitReadback(request(binding), secret)
	require.NoError(t, err)
	require.Empty(t, admission.Identity.SessionID)
	first, err := delivery.Commit(request(binding), admission, user.ID, "", "", nil)
	require.NoError(t, err)
	_, err = delivery.AdmitReadback(request(binding), secret)
	require.ErrorIs(t, err, ErrBrowserCredentialMissing)
	_, err = delivery.AdmitReadback(request(binding, first), other)
	require.ErrorIs(t, err, ErrBrowserIdentityMismatch)
	_, legacyOK, err := svc.ResolveSessionToken(t.Context(), first.Value, "")
	require.NoError(t, err)
	require.False(t, legacyOK, "a bound session token cannot select a legacy session")
	_, err = delivery.BeginBinding(request(first), other)
	require.ErrorIs(t, err, ErrBrowserBindingProof)

	admission, err = delivery.AdmitReadback(request(binding, first), secret)
	require.NoError(t, err)
	require.Equal(t, user.ID, admission.Identity.UserID)
	second, err := delivery.Commit(request(binding, first), admission, user.ID, "", "", nil)
	require.NoError(t, err)
	require.NotEqual(t, first.Name, second.Name)
	_, err = delivery.AdmitReadback(request(binding, first), secret)
	require.ErrorIs(t, err, ErrBrowserCredentialMissing)
	verified, err := delivery.AdmitReadback(request(first, binding, second), secret)
	require.NoError(t, err)
	require.NotEqual(t, admission.Identity.SessionID, verified.Identity.SessionID)

	// Revocation retires the owner immediately without requiring a new
	// browser readback. A pending attempt still carries the old revision.
	require.NoError(t, svc.Logout(t.Context(), verified.Identity.SessionID, user.ID))
	empty, err := delivery.AdmitNavigation(request(binding))
	require.NoError(t, err)
	require.Empty(t, empty.Identity.SessionID)
	require.Greater(t, empty.revision, verified.revision)
	_, err = delivery.Commit(request(binding, second), verified, user.ID, "", "", nil)
	require.Error(t, err)
}
