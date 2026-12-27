package service

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository"
	"github.com/stretchr/testify/require"
)

type deliveryStatusRaceRepository struct {
	repository.MessageRepository

	admissions          atomic.Int32
	secondAdmission     chan struct{}
	blockedWriteStarted chan struct{}
	releaseBlockedWrite chan struct{}
	blockedWriteOnce    sync.Once
	releaseWriteOnce    sync.Once
}

type deliveryStatusContextRepository struct {
	repository.MessageRepository

	acquiredContexts     chan context.Context
	blockedReadMessageID string
	blockedReadStarted   chan struct{}
}

func (r *deliveryStatusContextRepository) AcquireMessageAdmission(
	ctx context.Context,
	messageID string,
) (context.Context, func(), error) {
	r.acquiredContexts <- ctx
	locker := r.MessageRepository.(interface {
		AcquireMessageAdmission(context.Context, string) (context.Context, func(), error)
	})
	return locker.AcquireMessageAdmission(ctx, messageID)
}

func (r *deliveryStatusContextRepository) GetMessage(
	ctx context.Context,
	messageID string,
) (*models.Message, error) {
	if messageID == r.blockedReadMessageID {
		close(r.blockedReadStarted)
		<-ctx.Done()
		return nil, ctx.Err()
	}
	return r.MessageRepository.GetMessage(ctx, messageID)
}

func (r *deliveryStatusRaceRepository) AcquireMessageAdmission(
	ctx context.Context,
	messageID string,
) (context.Context, func(), error) {
	if r.admissions.Add(1) == 2 {
		close(r.secondAdmission)
	}
	locker := r.MessageRepository.(interface {
		AcquireMessageAdmission(context.Context, string) (context.Context, func(), error)
	})
	return locker.AcquireMessageAdmission(ctx, messageID)
}

func (r *deliveryStatusRaceRepository) UpdateMessage(ctx context.Context, message *models.Message) error {
	if message.Metadata[models.MessageMetaKeyDeliveryStatus] == models.MessageDeliveryStatusBlocked {
		r.blockedWriteOnce.Do(func() {
			close(r.blockedWriteStarted)
			<-r.releaseBlockedWrite
		})
	}
	return r.MessageRepository.UpdateMessage(ctx, message)
}

func (r *deliveryStatusRaceRepository) releaseBlocked() {
	r.releaseWriteOnce.Do(func() { close(r.releaseBlockedWrite) })
}

func TestSetUserMessageDeliveryStatusFallbackRace(t *testing.T) {
	svc, bus, repo := newMessageTestService(t)
	ctx := context.Background()
	message := seedMessage(t, repo, &models.Message{
		ID: "message-fallback-race", Content: "Continue with the request",
		AuthorType: models.MessageAuthorUser,
		Metadata:   map[string]interface{}{"sender_task_id": "task-sender"},
	})
	raceRepo := &deliveryStatusRaceRepository{
		MessageRepository:   repo,
		secondAdmission:     make(chan struct{}),
		blockedWriteStarted: make(chan struct{}),
		releaseBlockedWrite: make(chan struct{}),
	}
	svc.messages = raceRepo
	bus.ClearEvents()
	t.Cleanup(raceRepo.releaseBlocked)

	blockedResult := make(chan error, 1)
	go func() {
		_, err := svc.SetUserMessageDeliveryStatus(
			ctx, message.ID, "sess-msg", models.MessageDeliveryStatusBlocked,
		)
		blockedResult <- err
	}()
	select {
	case <-raceRepo.blockedWriteStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("blocked delivery update did not reach its write barrier")
	}

	deliveredResult := make(chan error, 1)
	go func() {
		_, err := svc.SetUserMessageDeliveryStatus(
			ctx, message.ID, "sess-msg", models.MessageDeliveryStatusDelivered,
		)
		deliveredResult <- err
	}()
	select {
	case <-raceRepo.secondAdmission:
	case <-time.After(2 * time.Second):
		t.Fatal("acceptance status did not contend for the message admission lock")
	}

	raceRepo.releaseBlocked()
	require.NoError(t, awaitDeliveryStatusRaceResult(t, blockedResult))
	require.NoError(t, awaitDeliveryStatusRaceResult(t, deliveredResult))

	stored, err := svc.GetMessage(ctx, message.ID)
	require.NoError(t, err)
	require.Equal(t, models.MessageDeliveryStatusDelivered,
		stored.Metadata[models.MessageMetaKeyDeliveryStatus])
	require.Equal(t, "task-sender", stored.Metadata["sender_task_id"])

	marked, err := svc.SetUserMessageDeliveryStatus(
		ctx, message.ID, "sess-msg", models.MessageDeliveryStatusBlocked,
	)
	require.NoError(t, err)
	require.True(t, marked)
	stored, err = svc.GetMessage(ctx, message.ID)
	require.NoError(t, err)
	require.Equal(t, models.MessageDeliveryStatusDelivered,
		stored.Metadata[models.MessageMetaKeyDeliveryStatus], "late recovery handling must not regress accepted delivery")

	updates := 0
	for _, event := range bus.GetPublishedEvents() {
		if event.Type == events.MessageUpdated {
			updates++
		}
	}
	require.Equal(t, 2, updates, "duplicate or stale status writes must not publish another update")
}

func TestSetUserMessageDeliveryStatusBoundsAdmissionAndReleasesOnCancellation(t *testing.T) {
	svc, _, repo := newMessageTestService(t)
	ctx := context.Background()
	message := seedMessage(t, repo, &models.Message{
		ID: "message-status-admission-context", Content: "Continue with the request",
		AuthorType: models.MessageAuthorUser,
	})
	workMessage := seedMessage(t, repo, &models.Message{
		ID: "message-status-work-context", Content: "Continue with another request",
		AuthorType: models.MessageAuthorUser,
	})
	repository := &deliveryStatusContextRepository{
		MessageRepository:    repo,
		acquiredContexts:     make(chan context.Context, 4),
		blockedReadMessageID: workMessage.ID,
		blockedReadStarted:   make(chan struct{}),
	}
	svc.messages = repository

	t.Run("cancellation while waiting for message admission", func(t *testing.T) {
		_, release, err := repo.AcquireMessageAdmission(ctx, message.ID)
		require.NoError(t, err)
		defer release()

		callCtx, cancel := context.WithCancel(ctx)
		result := make(chan error, 1)
		completed := false
		defer func() {
			cancel()
			if !completed {
				select {
				case <-result:
				case <-time.After(2 * time.Second):
					t.Error("cancelled delivery status admission did not finish")
				}
			}
		}()
		go func() {
			_, err := svc.SetUserMessageDeliveryStatus(
				callCtx, message.ID, "sess-msg", models.MessageDeliveryStatusDelivered,
			)
			result <- err
		}()

		var admissionCtx context.Context
		select {
		case admissionCtx = <-repository.acquiredContexts:
		case <-time.After(2 * time.Second):
			t.Fatal("delivery status admission was not attempted")
		}
		deadline, hasDeadline := admissionCtx.Deadline()
		require.True(t, hasDeadline, "no-deadline callers must receive a bounded admission context")
		require.Greater(t, time.Until(deadline), time.Duration(0))
		require.LessOrEqual(t, time.Until(deadline), messageDeliveryStatusTimeout)
		cancel()
		resultErr := awaitDeliveryStatusRaceResult(t, result)
		completed = true
		require.ErrorIs(t, resultErr, context.Canceled)
	})

	t.Run("cancellation during message work releases admission", func(t *testing.T) {
		callCtx, cancel := context.WithCancel(ctx)
		result := make(chan error, 1)
		completed := false
		defer func() {
			cancel()
			if !completed {
				select {
				case <-result:
				case <-time.After(2 * time.Second):
					t.Error("cancelled delivery status work did not finish")
				}
			}
		}()
		go func() {
			_, err := svc.SetUserMessageDeliveryStatus(
				callCtx, workMessage.ID, "sess-msg", models.MessageDeliveryStatusDelivered,
			)
			result <- err
		}()

		var admissionCtx context.Context
		select {
		case admissionCtx = <-repository.acquiredContexts:
		case <-time.After(2 * time.Second):
			t.Fatal("delivery status admission was not attempted")
		}
		deadline, hasDeadline := admissionCtx.Deadline()
		require.True(t, hasDeadline, "the work context must stay bounded after admission")
		require.Greater(t, time.Until(deadline), time.Duration(0))
		require.LessOrEqual(t, time.Until(deadline), messageDeliveryStatusTimeout)
		select {
		case <-repository.blockedReadStarted:
		case <-time.After(2 * time.Second):
			t.Fatal("delivery status read did not reach its cancellation barrier")
		}
		cancel()
		resultErr := awaitDeliveryStatusRaceResult(t, result)
		completed = true
		require.ErrorIs(t, resultErr, context.Canceled)

		reacquireCtx, reacquireCancel := context.WithTimeout(ctx, time.Second)
		defer reacquireCancel()
		_, release, err := repo.AcquireMessageAdmission(reacquireCtx, workMessage.ID)
		require.NoError(t, err, "cancelled work must release its message admission lease")
		release()
	})
}

func awaitDeliveryStatusRaceResult(t *testing.T, result <-chan error) error {
	t.Helper()
	select {
	case err := <-result:
		return err
	case <-time.After(2 * time.Second):
		t.Fatal("delivery status update did not finish")
		return nil
	}
}
