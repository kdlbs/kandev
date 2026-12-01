package auth

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/user/models"
)

func TestSSOAccountProvisioningDoesNotLinkAnExistingEmail(t *testing.T) {
	const (
		origin   = "https://app.example.test"
		plugin   = "fixture-provider"
		provider = "oidc"
		issuer   = "https://idp.example.test"
		address  = "existing@example.test"
	)
	f := newServiceFixture(t, true)
	svc := f.svc
	_, _, err := svc.Setup(t.Context(), "operator@example.test", "operatorPassword123", "Operator", "", "")
	require.NoError(t, err)
	existing := &models.User{ID: "existing-user", Email: address, OrgID: "different-org", Role: models.RoleAdmin, Status: models.StatusActive}
	require.NoError(t, svc.users.CreateUser(t.Context(), existing))
	delivery, err := NewBrowserDelivery(svc, []byte(strings.Repeat("k", 32)), origin)
	require.NoError(t, err)
	secret := base64.RawURLEncoding.EncodeToString([]byte(strings.Repeat("s", 32)))
	r := httptest.NewRequest(http.MethodPost, origin, nil)
	binding, err := delivery.BeginBinding(r, secret)
	require.NoError(t, err)
	r.AddCookie(binding)
	admission, err := delivery.AdmitReadback(r, secret)
	require.NoError(t, err)

	in := SSOAdapterRequest{PluginID: plugin, ProviderID: provider, Pins: SSOAdapterPins{Issuer: issuer, Enabled: true}}
	claims := SSOAssertion{Version: 2, AuthProvider: provider, Issuer: issuer, Subject: "account-subject", Email: address, EmailVerified: true}
	target := SSOSignInTarget{Guard: func(context.Context, *sqlx.Tx) error { return nil }}
	planned, err := svc.PrepareSSOSignIn(t.Context(), in, claims, target)
	require.NoError(t, err)
	cookie, err := delivery.Commit(r, admission, planned.UserID, "", "", planned.Apply)
	require.ErrorIs(t, err, SSONotAllowed)
	require.Nil(t, cookie)
	_, err = svc.store.LookupSSOIdentity(t.Context(), plugin, provider, claims.Subject)
	require.ErrorIs(t, err, store.ErrNotFound)
	retained, err := svc.users.GetUser(t.Context(), existing.ID)
	require.NoError(t, err)
	require.Equal(t, existing.OrgID, retained.OrgID)
	require.Equal(t, existing.Role, retained.Role)

	claims.Email = "new-member@example.test"
	planned, err = svc.PrepareSSOSignIn(t.Context(), in, claims, target)
	require.NoError(t, err)
	cookie, err = delivery.Commit(r, admission, planned.UserID, "", "", planned.Apply)
	require.NoError(t, err)
	r.AddCookie(cookie)
	verified, err := delivery.AdmitReadback(r, secret)
	require.NoError(t, err)
	link, err := svc.store.LookupSSOIdentity(t.Context(), plugin, provider, claims.Subject)
	require.NoError(t, err)
	require.Equal(t, link.UserID, verified.Identity.UserID)
	require.Equal(t, "member", string(verified.Identity.Role))
	require.False(t, verified.Identity.Instance)
}
