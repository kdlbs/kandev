package store

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/testutil"
)

func TestBrowserSlotCommitSQLite(t *testing.T) {
	checkBrowserSlotCommit(t, newTestStore(t))
}

func TestBrowserSlotCommitPostgres(t *testing.T) {
	database := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	s, err := New(database, database)
	require.NoError(t, err)
	checkBrowserSlotCommit(t, s)
}

func browserSlotTestSession(i int, now time.Time) Session {
	return Session{
		ID: fmt.Sprintf("session-%d", i), UserID: "operator", TokenHash: fmt.Sprintf("digest-%d", i),
		CreatedAt: now, LastSeenAt: now, ExpiresAt: now.Add(time.Hour),
	}
}

func checkBrowserSlotCommit(t *testing.T, s *Store) {
	t.Helper()
	const id = "browser-a"
	ctx := t.Context()
	now := time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)
	lease, err := s.IssueBrowserLease(ctx, id, now)
	require.NoError(t, err)
	owner, err := s.ConfirmBrowserLease(ctx, id, lease, now)
	require.NoError(t, err)
	first := owner
	var predecessor string
	for revision := 1; revision <= 8; revision++ {
		session := browserSlotTestSession(revision, now)
		name := fmt.Sprintf("credential_%d", revision)
		slot, err := s.CommitBrowserCredential(ctx, id, owner.Revision, predecessor, &session, name, func() time.Time { return now }, nil)
		require.NoError(t, err)
		require.Equal(t, int64(revision), slot.Revision)
		require.Equal(t, name, slot.Name)
		owner, err = s.BrowserOwner(ctx, id, now)
		require.NoError(t, err)
		require.Equal(t, session.ID, owner.SessionID)
		if predecessor != "" {
			_, err := s.GetSessionByTokenHash(ctx, predecessor)
			require.ErrorIs(t, err, ErrNotFound, "the predecessor must be invalidated atomically")
		}
		predecessor = session.TokenHash
	}
	loser := browserSlotTestSession(9, now)
	apply := func(context.Context, *sqlx.Tx) error {
		t.Error("refused credential attempt reached account mutation")
		return nil
	}
	_, err = s.CommitBrowserCredential(ctx, id, first.Revision, "", &loser, "credential_9", func() time.Time { return now }, apply)
	require.ErrorIs(t, err, ErrBrowserPredecessorChanged)
	_, err = s.CommitBrowserCredential(ctx, id, owner.Revision, predecessor, &loser, "credential_9", func() time.Time { return now }, apply)
	require.ErrorIs(t, err, ErrBrowserSlotLimit)
	late := now.Add(2 * time.Hour)
	loser = browserSlotTestSession(9, late)
	_, err = s.CommitBrowserCredential(ctx, id, owner.Revision, predecessor, &loser, "credential_9", func() time.Time { return late }, apply)
	require.ErrorIs(t, err, ErrBrowserSlotLimit, "time alone must not release delivery reservations")
	_, err = s.GetSessionByTokenHash(ctx, loser.TokenHash)
	require.ErrorIs(t, err, ErrNotFound)
	current, err := s.GetSessionByTokenHash(ctx, predecessor)
	require.NoError(t, err)
	require.Equal(t, owner.SessionID, current.ID)
	checkBrowserCausalCleanup(t, s, id, owner, current.TokenHash, now)
}

func checkBrowserCausalCleanup(t *testing.T, s *Store, id string, owner BrowserOwner, currentHash string, now time.Time) {
	t.Helper()
	ctx := t.Context()
	candidate := browserSlotTestSession(9, now)
	const (
		firstName = "credential_1"
		nextName  = "credential_9"
	)
	mismatch, err := s.BeginBrowserCleanup(ctx, id, map[string]string{firstName: "wrong"}, now)
	require.NoError(t, err)
	require.Empty(t, mismatch)
	observation := map[string]string{firstName: browserSlotTestSession(1, now).TokenHash}
	cleanup, err := s.BeginBrowserCleanup(ctx, id, observation, now)
	require.NoError(t, err)
	require.Equal(t, []string{firstName}, cleanup.Names)
	require.NotEmpty(t, cleanup.ID)
	require.ErrorIs(t, s.ConfirmBrowserCleanup(ctx, id, "", nil, now), ErrBrowserCleanupProof)
	_, err = s.CommitBrowserCredential(ctx, id, owner.Revision, currentHash, &candidate, nextName, func() time.Time { return now }, nil)
	require.ErrorIs(t, err, ErrBrowserSlotLimit)
	require.NoError(t, s.ConfirmBrowserCleanup(ctx, id, cleanup.ID, observation, now))
	require.ErrorIs(t, s.ConfirmBrowserCleanup(ctx, id, cleanup.ID, nil, now), ErrBrowserCleanupProof)
	_, err = s.CommitBrowserCredential(ctx, id, owner.Revision, currentHash, &candidate, nextName, func() time.Time { return now }, nil)
	require.ErrorIs(t, err, ErrBrowserSlotLimit)
	cleanup, err = s.BeginBrowserCleanup(ctx, id, nil, now)
	require.NoError(t, err)
	reopened, err := New(s.db, s.ro)
	require.NoError(t, err)
	require.NoError(t, reopened.ConfirmBrowserCleanup(ctx, id, cleanup.ID, nil, now))
	verified, err := reopened.ReadBrowserSlot(ctx, id, now)
	require.NoError(t, err)
	checkBrowserCredentialRollback(t, reopened, id, verified, currentHash, now)
	slot, err := reopened.CommitBrowserCredential(ctx, id, owner.Revision, currentHash, &candidate, nextName, func() time.Time { return now }, nil)
	require.NoError(t, err)
	require.Equal(t, nextName, slot.Name)
	late := now.Add(2 * time.Hour)
	retired, err := reopened.ConfirmBrowserLease(ctx, id, "old-authenticated-envelope", late)
	require.NoError(t, err)
	require.Empty(t, retired.SessionID)
	require.Equal(t, slot.Revision+1, retired.Revision)
	candidate = browserSlotTestSession(10, late)
	_, err = reopened.CommitBrowserCredential(ctx, id, retired.Revision, "", &candidate, "credential_10", func() time.Time { return late }, nil)
	require.ErrorIs(t, err, ErrBrowserSlotLimit)
}

func checkBrowserCredentialRollback(t *testing.T, s *Store, ownerID string, slot BrowserSlot, hash string, now time.Time) {
	t.Helper()
	ctx := t.Context()
	next := browserSlotTestSession(10, now)
	_, err := s.CommitBrowserCredential(ctx, ownerID, slot.Revision, hash, &next, "credential_10", func() time.Time { return now }, func(ctx context.Context, tx *sqlx.Tx) error {
		pending := &SSOIdentity{
			UserID: next.UserID, PluginID: "test-plugin", ProviderID: "oidc",
			Issuer: "https://idp.example.test", Subject: "transaction-rollback", CreatedAt: now,
		}
		if err := pending.Insert(ctx, tx); err != nil {
			return err
		}
		return ErrBrowserPredecessorChanged
	})
	require.ErrorIs(t, err, ErrBrowserPredecessorChanged)
	_, err = GetSSOIdentity(ctx, s.ro, "test-plugin", "oidc", "transaction-rollback")
	require.ErrorIs(t, err, ErrNotFound)
	current, err := s.ReadBrowserSlot(ctx, ownerID, now)
	require.NoError(t, err)
	require.Equal(t, slot, current)
}
