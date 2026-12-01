package httpcookie

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSSOBrowserNamespaceSelectsOnlyTheOwnedRevision(t *testing.T) {
	const binding = "kandev-binding-id"
	first := NewBrowserNamespace(443, "custom_session")
	otherPort := NewBrowserNamespace(9443, "custom_session")
	otherBase := NewBrowserNamespace(443, "other_session")
	current := first.SlotName(binding, 4)
	old := first.SlotName(binding, 3)
	other := otherPort.SlotName(binding, 4)
	require.Equal(t, "__Host-kandev-sso", first.BindingName())
	require.Equal(t, "__Host-kandev-sso_9443", otherPort.BindingName())
	require.True(t, strings.HasPrefix(current, "__Host-kandev-session-v2_443_"))
	require.NotContains(t, current, "custom_session")
	require.NotEqual(t, current, other)
	require.NotEqual(t, current, otherBase.SlotName(binding, 4))
	require.False(t, first.IsCredentialName(other))
	require.True(t, first.IsCredentialName(otherBase.SlotName(binding, 4)))
	require.True(t, first.IsCredentialName(old))

	r := &http.Request{Header: make(http.Header)}
	for range 16 {
		r.Header.Add("Cookie", old+"=old")
		r.Header.Add("Cookie", other+"=other-port")
	}
	value, err := first.CurrentSlot(r, binding, 4)
	require.NoError(t, err)
	require.Empty(t, value, "a missing current slot does not fall back")
	r.Header.Add("Cookie", current+"=correct")
	value, err = first.CurrentSlot(r, binding, 4)
	require.NoError(t, err)
	require.Equal(t, "correct", value)
	r.Header.Add("Cookie", current+"=ambiguous")
	_, err = first.CurrentSlot(r, binding, 4)
	require.ErrorIs(t, err, ErrAmbiguousBrowserCookie)
}
