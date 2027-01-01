package sshconnections

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func savedTestResult(t *testing.T, c Connection) map[string]any {
	t.Helper()
	data, err := json.Marshal(c)
	require.NoError(t, err)
	var value map[string]any
	require.NoError(t, json.Unmarshal(data, &value))
	result, ok := value["last_test"].(map[string]any)
	require.True(t, ok, "completed sign-in result must be persisted")
	return result
}

// @covers AC-EXECUTORS-SSH-SETUP-002.1, 002.3, 002.4
func TestLastTestPersistsSafeFailureAndSuccess(t *testing.T) {
	s, ctx := identityService(t)
	identity, err := s.CreateIdentity(ctx, CreateIdentityRequest{RequestID: uuid.NewString(), Label: "key", Kind: "agent", Reference: filepath.Join(t.TempDir(), "missing.sock")})
	require.NoError(t, err)
	route := savePinnedProbeTestRoute(t, s, ctx, Connection{ID: "result", Host: "host.invalid", Port: 22, User: "user", IdentityID: identity.ID})
	before := time.Now().UTC()
	_, err = s.TestConnection(ctx, route.Destination.ID, route.Stamp)
	var failure *ProbeFailure
	require.ErrorAs(t, err, &failure)
	reopened := NewService(true, s.store, s.vault)
	saved, err := reopened.GetConnection(ctx, route.Destination.ID)
	require.NoError(t, err)
	result := savedTestResult(t, saved.Destination)
	require.Equal(t, route.Stamp, result["stamp"])
	require.Equal(t, codeAgentUnavailable, result["code"])
	require.Equal(t, hopDestination, result["hop"])
	at, err := time.Parse(time.RFC3339Nano, result["at"].(string))
	require.NoError(t, err)
	require.False(t, at.Before(before))
	require.Empty(t, saved.Destination.VerifiedRoute)
	verified, err := s.recordProbe(ctx, "admin", saved, nil)
	require.NoError(t, err)
	result = savedTestResult(t, verified.Destination)
	require.Equal(t, verified.Stamp, verified.Destination.VerifiedRoute)
	require.Empty(t, result["code"])
	require.Empty(t, result["hop"])
}

func TestLastTestCannotBeForgedAndBecomesStaleAfterEdit(t *testing.T) {
	s, ctx := identityService(t)
	identity, err := s.CreateIdentity(ctx, CreateIdentityRequest{RequestID: uuid.NewString(), Label: "key", Kind: "generate"})
	require.NoError(t, err)
	var connection Connection
	require.NoError(t, json.Unmarshal([]byte(`{"id":"forgery","host":"host.invalid","port":22,"user":"user","last_test":{"stamp":"forged","at":"2026-01-01T00:00:00Z"}}`), &connection))
	connection.IdentityID = identity.ID
	saved, err := s.store.SaveConnection(ctx, connection, 0)
	require.NoError(t, err)
	data, err := json.Marshal(saved)
	require.NoError(t, err)
	require.NotContains(t, string(data), "forged")
	route, err := s.GetConnection(ctx, saved.ID)
	require.NoError(t, err)
	recorded, err := s.recordProbe(ctx, "admin", route, errors.New("private remote diagnostic"))
	require.NoError(t, err)
	result := savedTestResult(t, recorded.Destination)
	require.Equal(t, "ssh_connection_failed", result["code"])
	recorded.Destination.Host = "changed.invalid"
	updated, err := s.store.SaveConnection(ctx, recorded.Destination, recorded.Destination.Version)
	require.NoError(t, err)
	changed, err := s.GetConnection(ctx, updated.ID)
	require.NoError(t, err)
	require.NotEqual(t, changed.Stamp, savedTestResult(t, changed.Destination)["stamp"])
}
