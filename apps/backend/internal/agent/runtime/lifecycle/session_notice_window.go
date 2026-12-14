package lifecycle

import (
	"fmt"
	"strings"

	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/streams"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

// startupModelProof is provider evidence for the model this startup attempt
// requested. Only authoritative, same-attempt observations are valid.
type startupModelProof struct {
	model      string
	generation uint64
	valid      bool
}

// startupModelNoticeWindow withholds recognized startup model warnings until
// the provider confirms which model this startup attempt will use. It is
// scoped to one startup attempt so a retry cannot borrow a successor's model.
type startupModelNoticeWindow struct {
	token                 uint64
	attemptKey            string
	requestedModel        string
	minProviderGeneration uint64
	open                  bool
	settled               bool
	closed                bool
	resolved              bool
	hide                  bool
	committed             int
	inFlight              int
}

type startupModelNoticeSettlement struct {
	token          uint64
	attemptKey     string
	requestedModel string
	confirmedModel string
	hasPending     bool
}

// beginStartupModelNoticeWindow replaces the previous window and returns the
// new token. Callers use the token to keep stale close/settle callbacks from
// operating on a successor window.
func (e *AgentExecution) beginStartupModelNoticeWindow(requestedModel string) uint64 {
	if e == nil {
		return 0
	}
	attemptKey := e.currentStartupAttemptID()
	if attemptKey == "" {
		attemptKey = fmt.Sprintf("%s:%d", e.ID, e.startupAttemptSnapshot())
	}
	requestedModel = strings.TrimSpace(requestedModel)
	e.startupNoticeMu.Lock()
	defer e.startupNoticeMu.Unlock()
	e.startupNoticeTokenSeq++
	e.startupNotice = &startupModelNoticeWindow{
		token:          e.startupNoticeTokenSeq,
		attemptKey:     attemptKey,
		requestedModel: requestedModel,
		open:           requestedModel != "",
	}
	return e.startupNotice.token
}

// updateStartupModelRequest records the model this attempt actually requested
// after override precedence and selection policy. An empty value disables
// withholding because no model is being restored.
func (e *AgentExecution) updateStartupModelRequest(requestedModel string, minProviderGeneration uint64) {
	if e == nil {
		return
	}
	requestedModel = strings.TrimSpace(requestedModel)
	e.startupNoticeMu.Lock()
	defer e.startupNoticeMu.Unlock()
	window := e.startupNotice
	if window == nil || window.settled {
		return
	}
	window.requestedModel = requestedModel
	window.open = requestedModel != ""
	window.minProviderGeneration = minProviderGeneration
}

// admitStartupModelNotice decides how one recognized warning is stored and
// registers the pending projection before any I/O. It never blocks stream
// processing on a future model event.
func (e *AgentExecution) admitStartupModelNotice(
	evidence *streams.SessionNoticeStartupModel,
	attemptID string,
	recovered bool,
) models.SessionNoticeVisibilityDecision {
	if e == nil || evidence == nil || !streams.ValidSessionNoticeStartupModel(*evidence) {
		return models.SessionNoticeVisibilityDecision{}
	}
	if attemptID != "" && attemptID != e.currentStartupAttemptID() {
		return models.SessionNoticeVisibilityDecision{}
	}
	e.startupNoticeMu.Lock()
	defer e.startupNoticeMu.Unlock()
	decision := startupNoticeAdmissionDecision(e.startupNotice, evidence, attemptID, recovered)
	if decision.Pending {
		e.startupNotice.inFlight++
	}
	return decision
}

func startupNoticeAdmissionDecision(
	window *startupModelNoticeWindow,
	evidence *streams.SessionNoticeStartupModel,
	attemptID string,
	recovered bool,
) models.SessionNoticeVisibilityDecision {
	if window == nil || window.requestedModel == "" {
		return models.SessionNoticeVisibilityDecision{}
	}
	if recovered && attemptID != window.attemptKey {
		// Recovery alone is not startup provenance: a replayed active-turn
		// warning or an unattributed receipt must keep normal delivery.
		return models.SessionNoticeVisibilityDecision{}
	}
	if window.closed && !recovered {
		// A live advisory received after prompt dispatch or ready-for-input is
		// no longer startup evidence and keeps normal delivery.
		return models.SessionNoticeVisibilityDecision{}
	}
	if window.settled {
		if window.hide && evidence.RecordedModel == window.requestedModel {
			return models.SessionNoticeVisibilityDecision{
				Suppress: true, Token: window.token, AttemptKey: window.attemptKey,
				RecordedModel: evidence.RecordedModel,
			}
		}
		return models.SessionNoticeVisibilityDecision{}
	}
	if !window.open {
		return models.SessionNoticeVisibilityDecision{}
	}
	return models.SessionNoticeVisibilityDecision{
		Pending: true, Token: window.token, AttemptKey: window.attemptKey,
		RecordedModel: evidence.RecordedModel,
	}
}

// settleStartupModelNoticeWindow closes admission with provider evidence for
// the final live model. It returns a settlement only when admitted projections
// already committed, so a pending insert can never race the resolving update.
func (e *AgentExecution) settleStartupModelNoticeWindow(
	token uint64,
	proof startupModelProof,
) (startupModelNoticeSettlement, bool) {
	e.startupNoticeMu.Lock()
	defer e.startupNoticeMu.Unlock()
	window := e.startupNotice
	if window == nil || window.settled || !windowMatchesToken(window, token) {
		return startupModelNoticeSettlement{}, false
	}
	window.settled = true
	window.open = false
	window.hide = startupModelProofMatches(window, proof)
	if window.inFlight > 0 {
		return startupModelNoticeSettlement{}, false
	}
	if window.committed == 0 {
		window.resolved = true
		return startupModelNoticeSettlement{}, false
	}
	return startupNoticeSettlement(window), true
}

func startupModelProofMatches(window *startupModelNoticeWindow, proof startupModelProof) bool {
	if window == nil || !proof.valid || window.requestedModel == "" || proof.model != window.requestedModel {
		return false
	}
	return proof.generation == 0 || window.minProviderGeneration == 0 ||
		proof.generation >= window.minProviderGeneration
}

// finishStartupModelNoticeProjection completes one admitted projection. When
// settlement arrived while the insert was in flight, the committed rows are
// resolved here. A failed final projection still releases earlier commits.
func (e *AgentExecution) finishStartupModelNoticeProjection(
	token uint64,
	attemptKey string,
	committed bool,
) (startupModelNoticeSettlement, bool) {
	if e == nil {
		return startupModelNoticeSettlement{}, false
	}
	e.startupNoticeMu.Lock()
	defer e.startupNoticeMu.Unlock()
	window := e.startupNotice
	if window == nil || window.token != token || window.attemptKey != attemptKey {
		return startupModelNoticeSettlement{}, false
	}
	if window.inFlight > 0 {
		window.inFlight--
	}
	if committed {
		window.committed++
	}
	if !window.settled || window.resolved || window.inFlight > 0 {
		return startupModelNoticeSettlement{}, false
	}
	if window.committed == 0 {
		window.resolved = true
		return startupModelNoticeSettlement{}, false
	}
	return startupNoticeSettlement(window), true
}

// closeStartupModelNoticeWindow closes admission at prompt dispatch,
// ready-for-input, or a terminal startup path. If settlement never arrived,
// the accepted warnings become visible and keep that decision.
func (e *AgentExecution) closeStartupModelNoticeWindow(token uint64) (startupModelNoticeSettlement, bool) {
	e.startupNoticeMu.Lock()
	defer e.startupNoticeMu.Unlock()
	window := e.startupNotice
	if window == nil || !windowMatchesToken(window, token) {
		return startupModelNoticeSettlement{}, false
	}
	window.closed = true
	if !window.settled {
		window.settled = true
		window.open = false
		window.hide = false
	}
	if window.resolved || window.inFlight > 0 {
		return startupModelNoticeSettlement{}, false
	}
	if window.committed == 0 {
		window.resolved = true
		return startupModelNoticeSettlement{}, false
	}
	return startupNoticeSettlement(window), true
}

func windowMatchesToken(window *startupModelNoticeWindow, token uint64) bool {
	return token == 0 || window.token == token
}

func startupNoticeSettlement(window *startupModelNoticeWindow) startupModelNoticeSettlement {
	confirmedModel := ""
	if window.hide {
		confirmedModel = window.requestedModel
	}
	return startupModelNoticeSettlement{
		token:          window.token,
		attemptKey:     window.attemptKey,
		requestedModel: window.requestedModel,
		confirmedModel: confirmedModel,
		hasPending:     window.committed > 0,
	}
}

// startupModelNoticeAttemptCurrent reports whether provider evidence belongs
// to the current startup attempt. The attempt identity wins; the generation is
// used only when the callback did not carry an attempt ID.
func (e *AgentExecution) startupModelNoticeAttemptCurrent(attemptID string, generation uint64) bool {
	if e == nil {
		return false
	}
	if attemptID != "" {
		return attemptID == e.currentStartupAttemptID()
	}
	return generation == 0 || generation == e.startupAttemptSnapshot()
}

func (e *AgentExecution) currentStartupNoticeToken() uint64 {
	if e == nil {
		return 0
	}
	e.startupNoticeMu.Lock()
	defer e.startupNoticeMu.Unlock()
	if e.startupNotice == nil {
		return 0
	}
	return e.startupNotice.token
}

func (e *AgentExecution) markStartupModelNoticeResolved(settlement startupModelNoticeSettlement) {
	if e == nil {
		return
	}
	e.startupNoticeMu.Lock()
	defer e.startupNoticeMu.Unlock()
	if e.startupNotice == nil || e.startupNotice.token != settlement.token ||
		e.startupNotice.attemptKey != settlement.attemptKey {
		return
	}
	e.startupNotice.resolved = true
}
