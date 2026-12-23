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
