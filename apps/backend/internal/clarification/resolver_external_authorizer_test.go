package clarification

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	taskmodels "github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

type externalAuthorizerMessageCreator struct {
	stubMessageCreator
	claimCalls int
}

func (c *externalAuthorizerMessageCreator) CompleteActiveClarificationBundle(
	ctx context.Context,
	pendingID, status string,
	responses map[string]interface{},
) ([]*taskmodels.Message, bool, error) {
	c.claimCalls++
	return c.stubMessageCreator.CompleteActiveClarificationBundle(ctx, pendingID, status, responses)
}

func TestResolverExternalAuthorizerUsesDurableOwnershipAndDenialPreventsClaim(t *testing.T) {
	const pendingID = "pending-external-authz"
	repo := &stubMessageStore{messages: map[string][]*taskmodels.Message{
		pendingID: {resolverDeliveryMessage(pendingID, "message-external-authz", "turn-1")},
	}}
	creator := &externalAuthorizerMessageCreator{}
	resolver := NewResolver(
		NewStore(time.Minute), repo, creator, &stubAuthorizer{}, nil, nil, nil, logger.Default(),
	)
	denied := errors.New("visible workspace action denied")
	var gotTaskID, gotSessionID string
	_, claimed, err := resolver.ResolveBundleWithAuthorizer(
		context.Background(), pendingID, resolverAnswer(),
		func(_ context.Context, taskID, sessionID string) error {
			gotTaskID, gotSessionID = taskID, sessionID
			return denied
		},
	)
	if claimed {
		t.Fatal("denied external response reported a claimed bundle")
	}
	if !errors.Is(err, denied) {
		t.Fatalf("authorization error = %v, want preserved %v", err, denied)
	}
	if gotTaskID != "task-1" || gotSessionID != "session-1" {
		t.Fatalf("authorization identity = (%q, %q), want durable ownership (task-1, session-1)", gotTaskID, gotSessionID)
	}
	if creator.claimCalls != 0 {
		t.Fatalf("claim calls = %d, want no claim after authorization denial", creator.claimCalls)
	}
}
