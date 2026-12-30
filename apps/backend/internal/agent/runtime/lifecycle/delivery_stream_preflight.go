package lifecycle

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

type deliveryStreamFailure struct {
	generation uint64
	err        error
}

func (e *AgentExecution) recordDeliveryStreamFailure(generation uint64, err error) {
	e.startupLifecycleMu.Lock()
	defer e.startupLifecycleMu.Unlock()
	if e.startupAttemptGeneration == generation {
		e.deliveryStreamConnectError.Store(&deliveryStreamFailure{generation: generation, err: err})
	}
}

func (e *AgentExecution) deliveryStreamFailureSnapshot() error {
	if failure := e.deliveryStreamConnectError.Load(); failure != nil && failure.generation == e.startupAttemptSnapshot() {
		return failure.err
	}
	return nil
}

func (e *AgentExecution) invalidateDeliveryStartupDialLocked() {
	if e.cancelDeliveryStartupDial != nil {
		e.cancelDeliveryStartupDial()
		e.cancelDeliveryStartupDial = nil
		e.deliveryStartupDialContext = nil
	}
}

func (e *AgentExecution) deliveryStartupDialLifetime(generation uint64) (context.Context, error) {
	e.startupLifecycleMu.Lock()
	defer e.startupLifecycleMu.Unlock()
	if e.startupAttemptGeneration != generation {
		return nil, errUpdatesStreamReattachSuperseded
	}
	if e.deliveryStartupDialContext == nil {
		e.deliveryStartupDialContext, e.cancelDeliveryStartupDial = context.WithCancel(context.Background())
	}
	return e.deliveryStartupDialContext, nil
}

func (sm *StreamManager) initialDeliveryReplayCursor(ctx context.Context, execution *AgentExecution, delivery AgentDeliveryRepository, client *agentctl.Client, streamID string) (uint64, error) {
	after, err := sm.deliveryReplayCursor(ctx, delivery, streamID)
	if err != nil || delivery == nil || execution.DeliveryIncarnationID == "" || execution.DeliveryHarnessGeneration == 0 {
		return after, err
	}
	status, err := client.GetDeliveryCursorStatus(ctx, streamID)
	if err != nil {
		if canUseLegacyEmptyDelivery(ctx, execution, delivery, streamID, err) {
			return after, nil
		}
		return 0, fmt.Errorf("read authenticated delivery descriptor: %w", err)
	}
	if canUseLegacyStorageDescriptor(ctx, execution, delivery, streamID, status) {
		return 0, nil
	}
	if err := validateAuthenticatedDeliveryDescriptor(execution, status); err != nil {
		return 0, err
	}
	if err := validateRecoveredStream(status); err != nil {
		return 0, err
	}
	if stream := status.Stream; stream != nil && (stream.HighWater > 1<<63-1 || stream.Acknowledged > stream.HighWater || stream.FirstRetained > stream.HighWater+1) {
		return 0, ErrDeliveryOwnerMismatch
	}
	if err := sm.projectReceivedDeliveryPrefix(ctx, execution, delivery, status); err != nil {
		return 0, err
	}
	after, err = authenticatedDeliveryReplayCursor(ctx, execution, delivery, status)
	if errors.Is(err, repoerrors.ErrAgentDeliveryCheckpointMissing) {
		if bootstrapErr := sm.receiveResumedBootstrapCheckpoint(ctx, execution, delivery, client, status); bootstrapErr != nil {
			return 0, bootstrapErr
		}
		return authenticatedDeliveryReplayCursor(ctx, execution, delivery, status)
	}
	return after, err
}

func hasCleanSetupReplayPrefix(status *agentctl.DeliveryStatus) bool {
	if status == nil {
		return false
	}
	stream := status.Stream
	return stream != nil && stream.FirstRetained == 1 && stream.Acknowledged == 0 &&
		!status.Unresolved && status.SubmissionCount == 0 && len(status.Submissions) == 0 && !status.SubmissionsTruncated
}

// A child can exit before ACP initialization commits the native owner, either
// within this execution or in a predecessor whose launch never committed one.
// While no native identity, SQL generation, cursor, or submission exists for the
// incarnation, replay its retained events from zero; the existing bootstrap
// processor waits for committed authority before writing receipts or acknowledgments.
// An explicit fresh-start replacement may also replay the selected stream whose
// committed SQL predecessor is exactly one positive generation behind it. Any
// receipt, projection, or acknowledgement still waits for the successor commit.
// Explicit history continuations retain their prepared-checkpoint admission.
func canReplayFreshBootstrapEvents(ctx context.Context, execution *AgentExecution, delivery AgentDeliveryRepository, status *agentctl.DeliveryStatus) bool {
	if execution == nil || execution.ForceContextContinuation || execution.ACPSessionID() != "" || execution.RequiredNativeConversationID != "" ||
		!hasCleanSetupReplayPrefix(status) {
		return false
	}
	if _, err := delivery.GetAgentDeliveryCursor(ctx, status.StreamID); !errors.Is(err, sql.ErrNoRows) {
		return false
	}
	reader, supported := delivery.(harnessGenerationReader)
	if !supported {
		return false
	}
	current, err := reader.GetCurrentHarnessSessionGeneration(ctx, execution.SessionID, execution.DeliveryIncarnationID)
	if execution.deliveryBootstrap.Load() {
		return execution.DeliveryHarnessGeneration == 1 && errors.Is(err, models.ErrTaskSessionNotFound)
	}
	return err == nil && execution.DeliveryHarnessGeneration > 1 && current != nil && current.Generation > 0 &&
		replacementGenerationPending(execution, current)
}

// An authorized context continuation can retain setup events before SQL
// commits its successor generation. Replay them from zero; event processing
// still waits for that commit before any receipt. Fresh-start replacements are
// admitted by canReplayFreshBootstrapEvents with its stricter identity checks.
func canReplaySuccessorSetupEvents(ctx context.Context, execution *AgentExecution, delivery AgentDeliveryRepository, status *agentctl.DeliveryStatus) bool {
	if execution == nil || !execution.ForceContextContinuation || execution.RequiredNativeConversationID != "" || !hasCleanSetupReplayPrefix(status) {
		return false
	}
	if _, err := delivery.GetAgentDeliveryCursor(ctx, status.StreamID); !errors.Is(err, sql.ErrNoRows) {
		return false
	}
	reader, supported := delivery.(harnessGenerationReader)
	if !supported {
		return false
	}
	current, err := reader.GetCurrentHarnessSessionGeneration(ctx, execution.SessionID, execution.DeliveryIncarnationID)
	if errors.Is(err, models.ErrTaskSessionNotFound) {
		return canReplayLegacyContinuationSetupEvents(ctx, execution, delivery)
	}
	return err == nil && !execution.deliveryBootstrap.Load() && execution.DeliveryHarnessGeneration > 1 &&
		current != nil && current.Generation > 0 && replacementGenerationPending(execution, current)
}

type legacyContinuationBootstrapReader interface {
	HasPreparedLegacyContinuationBootstrap(context.Context, string, string, string) (bool, error)
}

func canReplayLegacyContinuationSetupEvents(ctx context.Context, execution *AgentExecution, delivery AgentDeliveryRepository) bool {
	if execution == nil || execution.DeliveryHarnessGeneration != 1 || !execution.deliveryBootstrap.Load() ||
		execution.SessionID == "" || execution.DeliveryIncarnationID == "" || execution.ID == "" {
		return false
	}
	prepared, supported := delivery.(legacyContinuationBootstrapReader)
	if !supported {
		return false
	}
	valid, err := prepared.HasPreparedLegacyContinuationBootstrap(ctx, execution.SessionID, execution.DeliveryIncarnationID, execution.ID)
	return err == nil && valid
}

func canUseLegacyEmptyDelivery(ctx context.Context, execution *AgentExecution, delivery AgentDeliveryRepository, streamID string, err error) bool {
	var response *agentctl.DeliveryHTTPError
	if execution.DeliveryMode == DurableDeliveryV1 || !errors.As(err, &response) ||
		(response.StatusCode != http.StatusNotFound && response.StatusCode != http.StatusNotImplemented) {
		return false
	}
	_, cursorErr := delivery.GetAgentDeliveryCursor(ctx, streamID)
	return errors.Is(cursorErr, sql.ErrNoRows)
}

type agentDeliveryInboxReader interface {
	ListUnprojectedAgentDeliveryEvents(context.Context, string, int) ([]*models.AgentDeliveryEvent, error)
}

func (sm *StreamManager) projectReceivedDeliveryPrefix(ctx context.Context, execution *AgentExecution, delivery AgentDeliveryRepository, status *agentctl.DeliveryStatus) error {
	cursor, err := delivery.GetAgentDeliveryCursor(ctx, status.StreamID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := validateAuthenticatedSQLDeliveryCursor(cursor, status); err != nil {
		return err
	}
	stream := status.Stream
	if stream != nil && uint64(cursor.ReceivedSequence) > stream.HighWater {
		return ErrDeliveryOwnerMismatch
	}
	if stream == nil || uint64(cursor.ProjectedSequence)+1 >= stream.FirstRetained || uint64(cursor.ReceivedSequence)+1 < stream.FirstRetained {
		return nil
	}
	reader, supported := delivery.(agentDeliveryInboxReader)
	if !supported {
		return ErrDeliveryRecoveryBlocked
	}
	for cursor.ProjectedSequence < cursor.ReceivedSequence {
		events, err := reader.ListUnprojectedAgentDeliveryEvents(ctx, status.StreamID, durableDeliveryReplayPageSize)
		if err != nil {
			return err
		}
		if len(events) == 0 {
			return ErrDeliveryRecoveryBlocked
		}
		if err := sm.projectReceivedDeliveryPage(ctx, execution, delivery, cursor, events); err != nil {
			return err
		}
	}
	return nil
}

func (sm *StreamManager) projectReceivedDeliveryPage(ctx context.Context, execution *AgentExecution, delivery AgentDeliveryRepository, cursor *models.AgentDeliveryCursor, events []*models.AgentDeliveryEvent) error {
	for _, event := range events {
		if event.Sequence != cursor.ProjectedSequence+1 || event.Sequence > cursor.ReceivedSequence || event.StreamID != cursor.StreamID ||
			event.SessionID != execution.SessionID || event.IncarnationID != execution.DeliveryIncarnationID || event.HarnessGeneration != int64(execution.DeliveryHarnessGeneration) {
			return ErrDeliveryOwnerMismatch
		}
		if err := sm.projectReceivedDeliveryEvent(ctx, execution, delivery, event); err != nil {
			return err
		}
		cursor.ProjectedSequence = event.Sequence
	}
	return nil
}

func canUseLegacyStorageDescriptor(ctx context.Context, execution *AgentExecution, delivery AgentDeliveryRepository, streamID string, status *agentctl.DeliveryStatus) bool {
	if status.Durable || status.Reason != durableDeliveryStorageNotDurable || execution.DeliveryMode == DurableDeliveryV1 {
		return false
	}
	_, err := delivery.GetAgentDeliveryCursor(ctx, streamID)
	return errors.Is(err, sql.ErrNoRows)
}
