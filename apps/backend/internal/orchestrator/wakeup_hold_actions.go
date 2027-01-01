package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/task/models"
)

type wakeupResumeMessageReader interface {
	GetSessionMessage(context.Context, string) (*models.Message, error)
}

type wakeupResumeActionKey struct {
	sessionID string
	revision  string
}

func (s *Service) loadWakeupHoldAction(
	ctx context.Context,
	sessionID string,
) (*models.TaskSession, any, *models.WakeupHold, error) {
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("load wakeup hold session: %w", err)
	}
	if session == nil {
		return nil, nil, nil, errors.New("load wakeup hold session: session not found")
	}
	raw, exists := session.Metadata[models.SessionMetaKeyWakeupHold]
	if !exists || raw == nil {
		return session, nil, nil, nil
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("encode wakeup hold: %w", err)
	}
	var hold models.WakeupHold
	if err := json.Unmarshal(encoded, &hold); err != nil {
		return nil, nil, nil, fmt.Errorf("decode wakeup hold: %w", err)
	}
	if hold.Revision == "" {
		return nil, nil, nil, errors.New("wakeup hold has no revision")
	}
	return session, raw, &hold, nil
}

func (s *Service) compareAndSetWakeupHold(
	ctx context.Context,
	sessionID string,
	expected, value any,
) (bool, error) {
	repo, ok := s.repo.(wakeupHoldMetadataCAS)
	if !ok {
		return false, errors.New("wakeup hold metadata compare-and-set is unavailable")
	}
	return repo.SetSessionMetadataKeyIfJSONValue(
		ctx, sessionID, models.SessionMetaKeyWakeupHold, expected, value,
	)
}

// AllowWakeups releases only the held revision supplied by the client.
func (s *Service) AllowWakeups(ctx context.Context, sessionID, revision string) error {
	session, raw, hold, err := s.loadWakeupHoldAction(ctx, sessionID)
	if err != nil {
		return err
	}
	if hold == nil {
		return nil
	}
	if hold.Revision != revision {
		return errors.New("wakeup hold revision changed")
	}
	if hold.State != models.WakeupHoldStateHeld {
		return errors.New("only a held wakeup can be allowed")
	}
	if err := s.clearLegacyOpenCodeWakeupPause(ctx, sessionID, hold.Revision); err != nil {
		return err
	}
	updated, err := s.compareAndSetWakeupHold(ctx, sessionID, raw, nil)
	if err != nil {
		return err
	}
	if !updated {
		_, _, current, readErr := s.loadWakeupHoldAction(ctx, sessionID)
		if readErr == nil && current == nil {
			return nil
		}
		return errors.New("wakeup hold revision changed")
	}
	s.publishWakeupHold(sessionID, nil)
	s.publishWakeupHoldSessionState(ctx, session.TaskID, sessionID)
	return nil
}

// ResumeBlockedWakeup admits one visible prompt for the current blocked revision.
func (s *Service) ResumeBlockedWakeup(ctx context.Context, sessionID, revision string) error {
	session, raw, hold, err := s.loadWakeupHoldAction(ctx, sessionID)
	if err != nil {
		return err
	}
	if hold == nil {
		return nil
	}
	if hold.Revision != revision {
		return errors.New("wakeup hold revision changed")
	}
	if hold.State != models.WakeupHoldStateBlocked || hold.Blocked == nil {
		return errors.New("wakeup hold is not blocked")
	}
	actionKey := wakeupResumeActionKey{sessionID: sessionID, revision: revision}
	if _, loaded := s.wakeupResumeInFlight.LoadOrStore(actionKey, struct{}{}); loaded {
		return nil
	}
	defer s.wakeupResumeInFlight.Delete(actionKey)
	messageID := wakeupResumeMessageID(sessionID, revision)
	if hold.ResumeRequested {
		return s.recoverWakeupResumeClaim(ctx, sessionID, revision, messageID)
	}
	claimed, err := s.claimWakeupResume(ctx, session, raw, hold)
	if err != nil {
		return err
	}
	if claimed == nil {
		return nil
	}
	return s.dispatchWakeupResume(ctx, session, sessionID, revision, messageID, claimed)
}

func (s *Service) recoverWakeupResumeClaim(
	ctx context.Context,
	sessionID, revision, messageID string,
) error {
	reader, ok := s.messageCreator.(wakeupResumeMessageReader)
	if !ok {
		return errors.New("resume wakeup status reader is unavailable")
	}
	message, err := reader.GetSessionMessage(ctx, messageID)
	if err != nil {
		return err
	}
	if message == nil {
		return s.clearWakeupResumeClaim(context.WithoutCancel(ctx), sessionID, revision)
	}
	if message.ID != messageID || message.TaskSessionID != sessionID ||
		message.AuthorType != models.MessageAuthorUser ||
		message.Metadata["wakeup_hold_revision"] != revision {
		return errors.New("resume wakeup message identity is uncertain")
	}
	return nil
}

func (s *Service) claimWakeupResume(
	ctx context.Context,
	session *models.TaskSession,
	raw any,
	hold *models.WakeupHold,
) (*models.WakeupHold, error) {
	claimed := *hold
	claimed.ResumeRequested = true
	updated, err := s.compareAndSetWakeupHold(ctx, session.ID, raw, &claimed)
	if err != nil {
		return nil, err
	}
	if !updated {
		_, _, current, readErr := s.loadWakeupHoldAction(ctx, session.ID)
		if readErr == nil && (current == nil ||
			(current.Revision == hold.Revision && current.ResumeRequested)) {
			return nil, nil
		}
		return nil, errors.New("wakeup hold revision changed")
	}
	s.publishWakeupHold(session.ID, &claimed)
	s.publishWakeupHoldSessionState(ctx, session.TaskID, session.ID)
	return &claimed, nil
}

func (s *Service) dispatchWakeupResume(
	ctx context.Context,
	session *models.TaskSession,
	sessionID, revision, messageID string,
	claimed *models.WakeupHold,
) error {
	prompt := buildWakeupResumePrompt(claimed.Blocked)
	if s.messageCreator == nil {
		if clearErr := s.clearWakeupResumeClaim(context.WithoutCancel(ctx), sessionID, revision); clearErr != nil {
			s.logger.Warn("failed to clear wakeup resume claim without a message creator",
				zap.String("session_id", sessionID),
				zap.Error(clearErr))
		}
		return errors.New("resume wakeup message creator is not configured")
	}
	_, err := s.promptTask(
		ctx, session.TaskID, sessionID, prompt, "", false, nil, true,
		launchOriginManual,
		promptTaskOptions{
			reserveTurnUntilDispatch: true,
			disableDispatchRetry:     true,
			beforeDispatch: func() error {
				return s.validateWakeupResumeClaim(ctx, sessionID, revision)
			},
			afterDispatchAdmission: func() error {
				return s.storeWakeupResumeMessage(ctx, messageID, session.TaskID, sessionID, revision, prompt)
			},
		},
	)
	if err == nil {
		return nil
	}
	if !wakeupResumeOutcomeMayBeAccepted(err) {
		if clearErr := s.clearWakeupResumeClaim(context.WithoutCancel(ctx), sessionID, revision); clearErr != nil {
			s.logger.Warn("failed to clear wakeup resume claim after prompt failure",
				zap.String("session_id", sessionID),
				zap.Error(clearErr))
		}
	}
	return err
}

func (s *Service) storeWakeupResumeMessage(
	ctx context.Context,
	messageID, taskID, sessionID, revision, prompt string,
) error {
	turnID := s.reservedPromptTurnID(sessionID)
	if turnID == "" {
		return errors.New("resume wakeup has no reserved turn")
	}
	return s.messageCreator.CreateUserMessageIdempotent(
		ctx, messageID, taskID, prompt, sessionID, turnID,
		map[string]interface{}{"wakeup_hold_revision": revision},
	)
}

func (s *Service) validateWakeupResumeClaim(ctx context.Context, sessionID, revision string) error {
	_, _, hold, err := s.loadWakeupHoldAction(ctx, sessionID)
	if err != nil {
		return err
	}
	if hold == nil || hold.Revision != revision ||
		hold.State != models.WakeupHoldStateBlocked || !hold.ResumeRequested {
		return errors.New("wakeup hold changed before resume dispatch")
	}
	return nil
}

func wakeupResumeMessageID(sessionID, revision string) string {
	return uuid.NewSHA1(
		uuid.NameSpaceURL,
		[]byte("kandev:wakeup-hold-resume:"+sessionID+":"+revision),
	).String()
}

func (s *Service) clearWakeupResumeClaim(ctx context.Context, sessionID, revision string) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	_, raw, hold, err := s.loadWakeupHoldAction(ctx, sessionID)
	if err != nil {
		return err
	}
	if hold == nil || hold.Revision != revision ||
		hold.State != models.WakeupHoldStateBlocked || !hold.ResumeRequested {
		return nil
	}
	hold.ResumeRequested = false
	updated, err := s.compareAndSetWakeupHold(ctx, sessionID, raw, hold)
	if err != nil {
		return err
	}
	if !updated {
		return errors.New("wakeup hold changed while checking resume status")
	}
	s.publishWakeupHold(sessionID, hold)
	s.publishWakeupHoldSessionState(ctx, "", sessionID)
	return nil
}

func wakeupResumeOutcomeMayBeAccepted(err error) bool {
	if errors.Is(err, agentruntime.ErrUncertainPromptDelivery) {
		return true
	}
	var accepted *acceptedPromptDispatchError
	return errors.As(err, &accepted)
}

func buildWakeupResumePrompt(blocked *models.BlockedWakeupInfo) string {
	var message strings.Builder
	message.WriteString("Kandev blocked an agent wakeup after Stop.")
	switch {
	case blocked != nil && blocked.Cause == "scheduled_prompt":
		message.WriteString(" A scheduled wakeup was withheld.")
	case blocked == nil || strings.TrimSpace(blocked.Title) == "":
		message.WriteString(" Kandev could not identify the job.")
	default:
		message.WriteString(" The latest finished job was ")
		message.WriteString(quoteWakeupResumeField(blocked.Title))
		if blocked.ExitCode != nil {
			message.WriteString(fmt.Sprintf(" (exit code %d)", *blocked.ExitCode))
		}
		message.WriteByte('.')
	}
	if blocked != nil && blocked.Cause != "scheduled_prompt" &&
		strings.TrimSpace(blocked.FirstToolTitle) != "" {
		message.WriteString(" A tool call had already started: ")
		message.WriteString(quoteWakeupResumeField(blocked.FirstToolTitle))
		message.WriteByte('.')
	}
	message.WriteString(" Continue the existing conversation using this outcome.")
	return message.String()
}

func quoteWakeupResumeField(value string) string {
	value = strings.Join(strings.Fields(value), " ")
	runes := []rune(value)
	if len(runes) > 256 {
		value = string(runes[:256]) + "…"
	}
	return strconv.Quote(value)
}

func (s *Service) publishWakeupHoldSessionState(ctx context.Context, taskID, sessionID string) {
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil {
		return
	}
	if taskID == "" {
		taskID = session.TaskID
	}
	updatedAt := session.UpdatedAt
	s.publishTaskSessionStateChanged(
		ctx, taskID, sessionID, session.State, session.State, session.ErrorMessage, &updatedAt, session,
	)
}
