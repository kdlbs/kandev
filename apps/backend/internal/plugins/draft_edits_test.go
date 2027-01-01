package plugins

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

type recordingDraftChecker struct {
	calls  int
	source string
}

func (c *recordingDraftChecker) Check(_ context.Context, _, _ string, source []byte) (CheckResult, error) {
	c.calls++
	c.source = string(source)
	return CheckResult{OK: true, Digest: sha256Hex(source), Module: source}, nil
}

func TestDraftCheckTargetedEditsApplyAllOrNothing(t *testing.T) {
	checker := &recordingDraftChecker{}
	store := NewDraftStore(t.TempDir(), checker)
	author := Author{UserID: "admin-1", WorkspaceID: "ws-1"}

	createdRaw, err := store.CreateDraft(context.Background(), author, DraftCreateRequest{
		RequestID: "create-1",
		Title:     "Counter",
		Recipe:    draftRecipeTodo,
		Source:    stringPtr("const label = 'Alpha';\nconst count = 1;\nexport function View() { return label + ':' + count; }\n"),
	})
	require.NoError(t, err)
	created := createdRaw.(DraftCreateResult)

	// Missing match fails atomically without incrementing revision or calling checker.
	_, err = store.CheckDraft(context.Background(), author, DraftCheckRequest{
		RequestID: "edit-missing",
		ID:        created.ID,
		BaseDraft: created.Revision,
		Title:     created.Title,
		Edits: []DraftEdit{
			{Old: "const label = 'Alpha';", New: "const label = 'Beta';"},
			{Old: "does not exist", New: "nope"},
		},
	})
	require.ErrorIs(t, err, ErrDraftValidation)
	require.Equal(t, 0, checker.calls)

	// Ambiguous (>1 match) fails atomically.
	_, err = store.CheckDraft(context.Background(), author, DraftCheckRequest{
		RequestID: "edit-ambiguous",
		ID:        created.ID,
		BaseDraft: created.Revision,
		Title:     created.Title,
		Edits:     []DraftEdit{{Old: "const ", New: "let "}},
	})
	require.ErrorIs(t, err, ErrDraftValidation)
	require.Equal(t, 0, checker.calls)

	// Valid sequential edits apply cleanly and compile the resulting source.
	checkedRaw, err := store.CheckDraft(context.Background(), author, DraftCheckRequest{
		RequestID: "edit-ok",
		ID:        created.ID,
		BaseDraft: created.Revision,
		Title:     created.Title,
		Edits: []DraftEdit{
			{Old: "const label = 'Alpha';", New: "const label = 'Beta';"},
			{Old: "const count = 1;", New: "const count = 2;"},
		},
	})
	require.NoError(t, err)
	checked := checkedRaw.(DraftCheckResult)
	require.True(t, checked.OK)
	require.Equal(t, int64(2), checked.Revision)
	require.Equal(t, 1, checker.calls)
	require.Contains(t, checker.source, "const label = 'Beta';")
	require.Contains(t, checker.source, "const count = 2;")

	// Reject providing both source and edits.
	_, err = store.CheckDraft(context.Background(), author, DraftCheckRequest{
		RequestID: "edit-both",
		ID:        created.ID,
		BaseDraft: checked.Revision,
		Title:     created.Title,
		Source:    "const x = 1;",
		Edits:     []DraftEdit{{Old: "Beta", New: "Gamma"}},
	})
	require.ErrorIs(t, err, ErrDraftValidation)
}
