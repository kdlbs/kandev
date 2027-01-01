package plugins

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCreateDraftUsesOptionalCompleteSource(t *testing.T) {
	store := NewDraftStore(t.TempDir(), &fakeDraftChecker{})
	author := testDraftAuthor("user-a", false, "ws-1")
	source := "export default function MyView() { return <div>Ready</div>; }"

	raw, err := store.CreateDraft(context.Background(), author, DraftCreateRequest{
		RequestID: "create-custom", Title: "My view", Recipe: "todo", Source: &source,
	})
	require.NoError(t, err)
	created := raw.(DraftCreateResult)
	require.Equal(t, source, created.Source)
	require.Equal(t, "todo", created.Recipe)
	_, err = store.CreateDraft(context.Background(), author, DraftCreateRequest{
		RequestID: "create-custom", Title: "My view", Recipe: "todo", Source: &source, DraftOnly: true,
	})
	require.ErrorIs(t, err, ErrDraftConflict, "draftOnly is part of the idempotent request contract")

	_, err = store.CreateDraft(context.Background(), author, DraftCreateRequest{
		RequestID: "create-empty", Title: "Empty", Recipe: "todo", Source: ptrString("  "),
	})
	require.ErrorIs(t, err, ErrDraftValidation)
	require.ErrorContains(t, err, "source must not be empty")
}

func TestDefaultDraftRequestHashesKeepLegacyShape(t *testing.T) {
	create := DraftCreateRequest{Title: "My view", Recipe: "todo"}
	require.Equal(t,
		draftPayloadHash("create", "My view", "todo"),
		draftCreatePayloadHash(create, "My view", "starter", ""),
	)
	check := DraftCheckRequest{ID: "chat-0123456789abcdef", BaseDraft: 1, Title: "My view", Source: "source"}
	require.Equal(t,
		draftPayloadHash("check", check.ID, "1", check.Title, check.Source),
		draftCheckPayloadHash(check),
	)
	check.DraftOnly = true
	require.NotEqual(t,
		draftPayloadHash("check", check.ID, "1", check.Title, check.Source),
		draftCheckPayloadHash(check),
	)
}

func ptrString(value string) *string { return &value }
