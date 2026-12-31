package gitlab

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

// movedTaskObserver refuses to hold a task that has left the workspace.
type movedTaskObserver struct {
	comparisonTargetObserverStub
	removed bool
}

func (*movedTaskObserver) ReserveTaskPlacement(context.Context, string, string) (context.Context, func(), error) {
	return nil, nil, repoerrors.ErrTaskRepositoryPlacementChanged
}

func (o *movedTaskObserver) RemoveComparisonTargetForChange(context.Context, string, string, string, string, int) error {
	o.removed = true
	return nil
}

// The comparison target goes only together with its association.
func TestTaskMRWritesRefuseMovedTask(t *testing.T) {
	svc, store, client := newTaskMRLinkService(t, DefaultHost)
	seedTaskMRLinkFixture(t, store, "ws-1", "task-1", "repo-1")
	setTaskMRRepositoryIdentity(t, store, "repo-1", DefaultHost, "acme/api")
	url := DefaultHost + "/acme/api/-/merge_requests/1"
	client.SeedMR("acme/api", &MR{IID: 1, Title: "MR", HeadBranch: "feature", WebURL: url, State: mrStateOpen, CreatedAt: time.Now().UTC()})
	link, err := svc.AssociateExistingMRByURL(context.Background(), "ws-1", "task-1", "repo-1", url)
	if err != nil {
		t.Fatal(err)
	}
	observer := &movedTaskObserver{}
	svc.SetComparisonTargetObserver(observer)
	// The association and its watch are written under one hold.
	if _, err := svc.AssociateExistingMRByURLForSession(context.Background(), "ws-1", "session-1", "task-1", "repo-1", url); !errors.Is(err, ErrTaskMRNotFound) {
		t.Fatalf("AssociateExistingMRByURLForSession = %v, want ErrTaskMRNotFound", err)
	}
	if _, err := svc.AutoLinkMRForBranch(context.Background(), "ws-1", "session-1", "task-1", "repo-1", "acme/api", "feature"); !errors.Is(err, ErrTaskMRNotFound) {
		t.Fatalf("AutoLinkMRForBranch = %v, want ErrTaskMRNotFound", err)
	}
	if watches, err := store.ListMRWatchesByTask(context.Background(), "task-1"); err != nil || len(watches) != 0 {
		t.Fatalf("watches of a moved task = %d, %v; want none", len(watches), err)
	}
	if err := svc.UnlinkTaskMR(context.Background(), "ws-1", link.ID); !errors.Is(err, ErrTaskMRNotFound) || observer.removed {
		t.Fatalf("UnlinkTaskMR = %v, target removed = %t; want ErrTaskMRNotFound and the target kept", err, observer.removed)
	}
}
