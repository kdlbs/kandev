package secrets

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestValueRevisionsChangeOnlyOnValueWrites(t *testing.T) {
	store := newTestSQLiteStore(t)
	ctx := context.Background()
	secret := &SecretWithValue{Secret: Secret{ID: "rev-secret", Name: "api-url"}, Value: "synthetic-one"}
	require.NoError(t, store.Create(ctx, secret))

	initial, err := store.ValueRevisions(ctx, []string{"rev-secret", "absent"})
	require.NoError(t, err)
	require.Equal(t, MissingValueRevision, initial["absent"])
	require.NotEqual(t, MissingValueRevision, initial["rev-secret"])

	renamed := "api-url-renamed"
	require.NoError(t, store.Update(ctx, "rev-secret", &UpdateSecretRequest{Name: &renamed}))
	afterRename, err := store.ValueRevisions(ctx, []string{"rev-secret"})
	require.NoError(t, err)
	require.Equal(t, initial["rev-secret"], afterRename["rev-secret"], "a rename must keep the value revision")

	value := "synthetic-two"
	require.NoError(t, store.Update(ctx, "rev-secret", &UpdateSecretRequest{Value: &value}))
	afterValue, err := store.ValueRevisions(ctx, []string{"rev-secret"})
	require.NoError(t, err)
	require.NotEqual(t, initial["rev-secret"], afterValue["rev-secret"], "a value write must change the revision")

	require.NoError(t, store.Update(ctx, "rev-secret", &UpdateSecretRequest{Value: &value}))
	sameValue, err := store.ValueRevisions(ctx, []string{"rev-secret"})
	require.NoError(t, err)
	require.NotEqual(t, afterValue["rev-secret"], sameValue["rev-secret"], "every value write stores a fresh nonce")
}
