package auth

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBrowserBindingIsStableAndOriginScoped(t *testing.T) {
	const (
		origin = "https://kandev.example.test"
		lease  = "6ed1d816-70a3-4f20-b184-cde01a4c5c96"
	)
	key := []byte(strings.Repeat("k", 32))
	proof, err := NewBrowserBindingProof(key, origin)
	require.NoError(t, err)
	secret := base64.RawURLEncoding.EncodeToString([]byte(strings.Repeat("s", 32)))
	owner, err := proof.Owner(secret)
	require.NoError(t, err)
	envelope := proof.Seal(owner, lease)
	restarted, err := NewBrowserBindingProof(key, origin+":443")
	require.NoError(t, err)
	gotOwner, gotLease, err := restarted.Open(envelope)
	require.NoError(t, err)
	require.Equal(t, owner, gotOwner)
	require.Equal(t, lease, gotLease)

	separate, err := NewBrowserBindingProof(key, origin+":8443")
	require.NoError(t, err)
	other, err := separate.Owner(secret)
	require.NoError(t, err)
	require.NotEqual(t, owner, other)
	_, _, err = separate.Open(envelope)
	require.ErrorIs(t, err, ErrBrowserBindingProof)
	_, _, err = restarted.Open(strings.Replace(envelope, lease, "049ac9ad-6faa-4857-b55b-bb4f1d8aeca6", 1))
	require.ErrorIs(t, err, ErrBrowserBindingProof)
	_, err = proof.Owner("not-a-bootstrap-secret")
	require.ErrorIs(t, err, ErrBrowserBindingProof)
}
