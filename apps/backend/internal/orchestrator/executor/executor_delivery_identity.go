package executor

import (
	"context"
	"errors"
	"fmt"

	"github.com/kandev/kandev/internal/task/models"
)

// RecoveryActionFreshStart is the explicit recovery action that replaces the
// session's native conversation.
const RecoveryActionFreshStart = "fresh_start"

type harnessSessionGenerationReader interface {
	GetCurrentHarnessSessionGeneration(context.Context, string, string) (*models.HarnessSessionGeneration, error)
}

// applyDeliveryIdentity resolves the durable stream owner before an executor
// launch. A process replacement keeps the same generation and stream; an
// explicit context continuation or fresh start advances the generation before
// its new native conversation can publish events.
func (e *Executor) applyDeliveryIdentity(
	ctx context.Context,
	req *LaunchAgentRequest,
	session *models.TaskSession,
) error {
	if req == nil || session == nil {
		return nil
	}
	incarnationID := session.QueueIncarnationID
	if incarnationID == "" {
		incarnationID = session.ID
	}
	current, generation, err := e.loadDeliveryGeneration(ctx, session.ID, incarnationID)
	if err != nil {
		return err
	}
	if current != nil {
		req.RuntimeAdapterVersion = current.AdapterVersion
		if req.RuntimeAdapterVersion == "" {
			req.RuntimeAdapterVersion = models.ACPAdapterVersionForNativeSession(
				session.Metadata, current.NativeSessionID,
			)
		}
	} else {
		nativeSessionID := req.RequiredNativeConversationID
		if nativeSessionID == "" {
			nativeSessionID = req.ACPSessionID
		}
		if nativeSessionID == "" {
			nativeSessionID = session.DownstreamACPSessionID
		}
		req.RuntimeAdapterVersion = models.ACPAdapterVersionForNativeSession(session.Metadata, nativeSessionID)
	}
	if current != nil && current.OriginalWorkspace != "" {
		req.OriginalWorkspacePath = current.OriginalWorkspace
	} else if req.OriginalWorkspacePath == "" {
		req.OriginalWorkspacePath = session.WorkspacePath
	}
	// Without a committed predecessor, a fresh start is the first generation.
	req.ReplaceNativeConversation = req.ReplaceNativeConversation && current != nil
	if (req.ForceContextContinuation || req.ReplaceNativeConversation) && current != nil {
		generation++
	}
	if req.RestartSynthesizedRestore {
		if req.InterruptedSubmissionID != "" || req.InterruptedStreamID != "" ||
			current == nil || req.RequiredNativeConversationID == "" ||
			current.NativeSessionID != req.RequiredNativeConversationID ||
			req.InterruptedHarnessGeneration == 0 ||
			uint64(current.Generation) != req.InterruptedHarnessGeneration ||
			req.ForceContextContinuation || req.ReplaceNativeConversation {
			return errors.New("restart-synthesized native continuation identity changed")
		}
		generation = current.Generation + 1
	} else if req.InterruptedSubmissionID != "" {
		if current == nil || req.RequiredNativeConversationID == "" || current.NativeSessionID != req.RequiredNativeConversationID || uint64(current.Generation) != req.InterruptedHarnessGeneration || req.InterruptedStreamID == "" || req.ForceContextContinuation {
			return errors.New("interrupted native continuation identity changed")
		}
		generation = current.Generation + 1
	}
	req.DeliveryIncarnationID = incarnationID
	req.DeliveryHarnessGeneration = uint64(generation)
	req.DeliveryStreamID = fmt.Sprintf("%s:g%d", incarnationID, generation)
	return nil
}

func (e *Executor) loadDeliveryGeneration(
	ctx context.Context,
	sessionID, incarnationID string,
) (*models.HarnessSessionGeneration, int64, error) {
	generation := int64(0)
	var current *models.HarnessSessionGeneration
	reader, ok := e.repo.(harnessSessionGenerationReader)
	if !ok {
		return nil, 1, nil
	}
	loaded, err := reader.GetCurrentHarnessSessionGeneration(ctx, sessionID, incarnationID)
	switch {
	case err == nil && loaded != nil:
		current = loaded
		generation = loaded.Generation
	case err == nil:
	case errors.Is(err, models.ErrTaskSessionNotFound):
	default:
		return nil, 0, fmt.Errorf("load current harness generation for delivery: %w", err)
	}
	if generation <= 0 {
		generation = 1
	}
	return current, generation, nil
}
