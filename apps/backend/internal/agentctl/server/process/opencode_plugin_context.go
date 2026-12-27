package process

import (
	"context"
	"fmt"
	"strconv"

	"github.com/kandev/kandev/internal/agentctl/server/adapter"
	"github.com/kandev/kandev/internal/agentctl/server/opencodeplugin"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

// commitContextWindowObservation validates and commits one per-step plugin
// context measurement through the same ordered durable journal as native
// context reports. The adapter fence is held across admission and commit so a
// native report or turn teardown cannot interleave with publication.
func (m *Manager) commitContextWindowObservation(
	ctx context.Context, admission opencodeplugin.Admission,
) (func(), error) {
	payload, err := validateContextWindowAdmission(admission)
	if err != nil {
		return nil, err
	}
	release, err := m.beginOpenCodePluginAdmission(admission)
	if err != nil {
		return nil, err
	}
	if admission.Check != nil && !admission.Check() {
		if release != nil {
			release()
		}
		return nil, opencodeplugin.ErrAdmissionRevoked
	}
	promptGeneration, _ := strconv.ParseUint(payload.TurnID, 10, 64)
	event := adapter.AgentEvent{
		Type:                   streams.EventTypeContextWindow,
		SessionID:              admission.NativeSessionID,
		ContextWindowSize:      payload.Size,
		ContextWindowUsed:      payload.Used,
		ContextWindowRemaining: max(payload.Size-payload.Used, 0),
		ContextEfficiency:      float64(payload.Used) / float64(payload.Size) * 100,
		ContextWindowPlugin:    true,
		PromptGeneration:       promptGeneration,
		DeliveryEventID:        admission.EventID,
	}

	// Serialize step ordering at the common agentctl boundary. A lost-ack retry
	// of an already committed identity still reaches journal conflict checks.
	m.contextWindowOrderMu.Lock()
	defer m.contextWindowOrderMu.Unlock()
	_, duplicateIdentity := m.deliveryEventIdentityType(ctx, admission.EventID)
	orderKey := fmt.Sprintf("%s:%d:%s", admission.NativeSessionID, admission.NativeGeneration, payload.TurnID)
	if !duplicateIdentity {
		if m.contextWindowOrderKey == orderKey && payload.StepOrdinal <= m.contextWindowOrderStep {
			if release != nil {
				release()
			}
			return nil, opencodeplugin.ErrAdmissionRevoked
		}
	}
	persisted, err := m.persistDeliveryEventContext(ctx, event)
	if release != nil {
		release()
	}
	if err != nil {
		return nil, err
	}
	if !duplicateIdentity {
		m.contextWindowOrderKey = orderKey
		m.contextWindowOrderStep = payload.StepOrdinal
	}
	return func() { m.sendUpdateBlockingRecorded(persisted) }, nil
}

func validateContextWindowAdmission(
	admission opencodeplugin.Admission,
) (*opencodeplugin.ContextWindowPayload, error) {
	payload := admission.ContextWindow
	if payload == nil || admission.EventID == "" ||
		admission.BehaviorID != opencodeplugin.BehaviorContextWindow {
		return nil, opencodeplugin.ErrAdmissionRevoked
	}
	if err := payload.Validate(); err != nil {
		return nil, opencodeplugin.ErrAdmissionRevoked
	}
	return payload, nil
}
