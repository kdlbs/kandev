package service

import (
	"context"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/analytics/models"
	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/common/usagehistory"
	"github.com/stretchr/testify/require"
)

type liveUsageRepository struct {
	fakeRepository
	read func(context.Context, string, string, string) (models.LiveUsageSource, error)
}

func (r *liveUsageRepository) ReadLiveUsageSource(ctx context.Context, workspace, task, session string) (models.LiveUsageSource, error) {
	return r.read(ctx, workspace, task, session)
}

func TestServiceReadLiveUsageSource(t *testing.T) {
	viewer := authn.Identity{UserID: "viewer", OrgID: "organization"}
	ctx := authn.WithIdentity(t.Context(), viewer)
	source := models.LiveUsageSource{ScopeID: "scope", TaskIncarnationID: "task-version", SessionIncarnationID: "session-version", TranscriptID: "transcript"}

	for _, test := range []struct {
		name string
		want models.LiveUsageSource
		err  error
	}{
		{name: "visible", want: source},
		{name: "denied", err: usagehistory.ErrNotVisible},
	} {
		t.Run(test.name, func(t *testing.T) {
			repo := &liveUsageRepository{read: func(gotCtx context.Context, workspace, task, session string) (models.LiveUsageSource, error) {
				gotViewer, ok := authn.IdentityFromContext(gotCtx)
				require.True(t, ok)
				require.Equal(t, viewer, gotViewer)
				require.Equal(t, []string{"workspace", "task", "session"}, []string{workspace, task, session})
				return test.want, test.err
			}}
			got, err := New(repo).ReadLiveUsageSource(ctx, "workspace", "task", "session")
			require.ErrorIs(t, err, test.err)
			require.Equal(t, test.want, got)
		})
	}

	t.Run("reader unavailable", func(t *testing.T) {
		got, err := New(&fakeRepository{}).ReadLiveUsageSource(ctx, "workspace", "task", "session")
		require.ErrorContains(t, err, "live usage source is unavailable")
		require.Empty(t, got)
	})
}
