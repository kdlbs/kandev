package gitlab

import "context"

type SubscribedMRTarget struct {
	WorkspaceID  string
	TaskID       string
	RepositoryID string
	GitLabHost   string
	ProjectPath  string
	MRIID        int
	Events       []string
}

type SubscribedMRProvider interface {
	ListSubscribedMRTargets(context.Context) ([]SubscribedMRTarget, error)
}

type subscribedMRTargetsFunc func(context.Context) ([]SubscribedMRTarget, error)

func (f subscribedMRTargetsFunc) ListSubscribedMRTargets(ctx context.Context) ([]SubscribedMRTarget, error) {
	return f(ctx)
}
