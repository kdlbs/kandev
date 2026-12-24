package acp

import (
	"context"
	"encoding/json"
	"maps"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/coder/acp-go-sdk"
	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agentctl/server/adapter/transport/shared"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

const (
	ompAgentID = "omp-acp"
	// ompJobGrace is how long a job stays running with no prompt open. OMP
	// reports jobs only while a prompt is open.
	ompJobGrace = 10 * time.Second
	// ompOutputLimit keeps a job update well below the delivery size limit.
	ompOutputLimit = 64 << 10

	ompJobBash = "bash"
	ompJobEval = "eval"
	ompJobTask = "task"
)

var ompJobStates = map[string]streams.RunState{
	string(streams.RunStateRunning):   streams.RunStateRunning,
	string(streams.RunStateCompleted): streams.RunStateCompleted,
	string(streams.RunStateFailed):    streams.RunStateFailed,
	toolStatusCancelled:               streams.RunStateInterrupted,
}

// ompJobReport is the job state one tool update carries in details.async.
type ompJobReport struct {
	kind          string
	state         streams.RunState
	exitCode      *int
	output        string
	truncated     bool
	inlineResults bool
	callFailed    bool
	// elapsed is when OMP made a task report, in milliseconds since the launch.
	elapsed float64
}

type ompJobOutcome struct {
	report     ompJobReport
	receivedAt time.Time
}

// ompCall is one live tool call. A call has at most one job, whatever job IDs
// its updates carry, because OMP reports a single state for the whole call.
type ompCall struct {
	tool             string
	startedAt        time.Time
	promptGeneration uint64
	command          string
	evalTitle        string
	taskTitle        string

	// reused marks a call ID that launched twice. Its job reports can no longer
	// be attributed, so it neither creates nor changes a job.
	reused bool

	// background is set once an update can come from a job of this call ID.
	background bool
	// inlineSent is set once an update that lists the results of a task's inline
	// children has reached the tool card, and inlineAt is when OMP made it.
	// returned is set once an update that only the call itself can send has.
	// closedCard keeps the card's content when the card closed first.
	inlineSent   bool
	inlineAt     float64
	returned     bool
	closedCard   *streams.NormalizedPayload
	earlyOutcome *ompJobOutcome
	job          *streams.WorkloadRunObservation
	work         ompWork
}

// ompWork records whether work of a call ID may still run in the OMP process.
// It is separate from the job, which does not show the later runs of a settled
// task or work on a reused call ID.
type ompWork struct {
	running bool
	// settled is set once the current launch reported a final state, and
	// settledAt is the elapsed time of the newest one.
	settled   bool
	settledAt float64
	// canWake is set for task jobs, whose agents can run again after they settle.
	canWake bool
	// unclear is set when reports can come from more than one launch, so that a
	// final state no longer shows that all work has stopped.
	unclear bool
	// runningAt is the elapsed time of the newest running report of the launch.
	runningAt float64
}

// relaunch records that the call ID launched again.
func (w *ompWork) relaunch() {
	w.unclear = w.unclear || w.running || w.canWake
	w.settled, w.settledAt, w.runningAt = false, 0, 0
}

// note applies a job report. The state covers all jobs of a launch, including
// later runs. OMP can deliver the call's return after newer reports, so an older
// state, final or running, does not replace a newer one.
func (w *ompWork) note(report ompJobReport, returned bool) {
	w.canWake = w.canWake || report.kind == ompJobTask
	switch {
	case report.state.IsTerminal():
		w.settled = true
		w.settledAt = max(w.settledAt, report.elapsed)
		w.running = w.running && (w.unclear || report.elapsed < w.runningAt)
	case w.unclear || !w.settled || (!returned && w.wokeAfter(report)):
		w.running = true
		w.runningAt = max(w.runningAt, report.elapsed)
	}
}

// wokeAfter reports whether a running report that follows a final state can come
// from a later run. A report without a time counts as one.
func (w *ompWork) wokeAfter(report ompJobReport) bool {
	return w.canWake && (report.elapsed == 0 || report.elapsed >= w.settledAt)
}

// routeOMPJobUpdate updates background work from an OMP tool notification. It
// reports whether the notification concerns only the job, in which case the tool
// card and foreground activity must not see it.
func (a *Adapter) routeOMPJobUpdate(
	sessionID string, notification acp.SessionNotification, promptGeneration uint64, receivedAt time.Time,
) bool {
	if !a.tracksOMPJobs() {
		return false
	}
	launch, update := notification.Update.ToolCall, notification.Update.ToolCallUpdate
	var event *AgentEvent
	var jobOnly bool
	switch {
	case launch != nil:
		jobOnly = !a.recordOMPLaunch(sessionID, launch, promptGeneration, receivedAt)
	case update != nil:
		event, jobOnly = a.observeOMPUpdate(sessionID, update, receivedAt)
	default:
		return false
	}
	if event != nil {
		shared.LogNormalizedEvent(shared.ProtocolACP, a.agentID, sessionID, event)
		a.sendUpdate(*event)
	}
	if jobOnly {
		if raw, err := json.Marshal(notification); err == nil {
			shared.LogRawEvent(shared.ProtocolACP, a.agentID, sessionID, "session_notification", raw)
		}
	}
	return jobOnly
}

// recordOMPLaunch reports whether the launch belongs to the bound session. A
// replaced session must not reach the cards of the current one, because both can
// use the same call ID.
func (a *Adapter) recordOMPLaunch(
	sessionID string, launch *acp.SessionUpdateToolCall, promptGeneration uint64, receivedAt time.Time,
) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed || sessionID != a.sessionID {
		return false
	}
	var tool string
	if launch.Name != nil {
		tool = *launch.Name
	}
	callID := string(launch.ToolCallId)
	if call := a.ompCalls[callID]; call != nil {
		call.tool, call.reused, call.background = tool, true, true
		call.inlineSent, call.returned, call.closedCard = false, false, nil
		call.work.relaunch()
		return true
	}
	if callID == "" || !ompMayStartJob(tool) {
		return true
	}
	input, _ := launch.RawInput.(map[string]any)
	a.ompCalls[callID] = &ompCall{
		tool:             tool,
		startedAt:        receivedAt,
		promptGeneration: promptGeneration,
		command:          ompText(input, "command"),
		evalTitle:        ompEvalTitle(input),
		taskTitle:        ompTaskTitle(input, launch.Title),
	}
	return true
}

// ompMayStartJob reports whether a launch can become a job. OMP names the tool
// on every launch, and only these three start jobs. A launch without a name is
// kept, so that its job is not missed.
func ompMayStartJob(tool string) bool {
	switch tool {
	case "", ompJobBash, ompJobEval, ompJobTask:
		return true
	default:
		return false
	}
}

func (a *Adapter) observeOMPUpdate(
	sessionID string, update *acp.SessionToolCallUpdate, receivedAt time.Time,
) (*AgentEvent, bool) {
	report, reported := readOMPJobReport(update.RawOutput)
	callID := string(update.ToolCallId)
	running := false
	defer func() {
		if running {
			a.promptTurnMu.Lock()
			defer a.promptTurnMu.Unlock()
			a.armOMPGraceIfIdle()
		}
	}()
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed || sessionID != a.sessionID {
		return nil, true
	}
	call := a.ompCalls[callID]
	if call == nil {
		return nil, false
	}
	jobOnly := a.routeOMPCardLocked(callID, call, update, report, reported)
	if !reported {
		return nil, jobOnly
	}
	returned, _ := ompCallResult(update.Status, report, reported)
	call.work.note(report, returned)
	if call.reused {
		return nil, jobOnly
	}
	observation := call.observe(callID, sessionID, report, receivedAt)
	running = call.job != nil && call.job.State == streams.RunStateRunning
	if observation == nil {
		return nil, jobOnly
	}
	return call.event(sessionID, observation), jobOnly
}

// routeOMPCardLocked reports whether an update belongs to the job alone. The
// tool card takes every update until it closes. A job can close it before the
// call returns, so a closed card still takes the call's own result once.
func (a *Adapter) routeOMPCardLocked(
	callID string, call *ompCall, update *acp.SessionToolCallUpdate, report ompJobReport, reported bool,
) bool {
	returned, failed := ompCallResult(update.Status, report, reported)
	inline := report.inlineResults && update.Status != nil && *update.Status == acp.ToolCallStatusCompleted
	returned = returned || (inline && call.olderThanInlineSent(report))
	if reported {
		call.background = true
		if call.reused && !call.ownsReport(report, returned || inline) {
			return true
		}
	}
	card, cardOpen := a.activeToolCalls[callID]
	if !cardOpen {
		return a.routeClosedOMPCardLocked(callID, call, update, report, returned, failed, inline)
	}
	call.returned = call.returned || returned
	if inline {
		call.inlineSent, call.inlineAt = true, report.elapsed
	}
	if !call.returned && report.state.IsTerminal() {
		call.closedCard = card
	}
	if failed {
		setOMPFailureText(card, update.RawOutput)
	}
	return false
}

// routeClosedOMPCardLocked lets through one update that may be the call's inline
// results, and the call's own return with those results or a failure. A job
// update can list the results but carry only a status line, so it does not stand
// in for the return.
func (a *Adapter) routeClosedOMPCardLocked(
	callID string, call *ompCall, update *acp.SessionToolCallUpdate, report ompJobReport, returned, failed, inline bool,
) bool {
	if call.background && (call.returned || (!failed && (!inline || (call.inlineSent && !returned)))) {
		return true
	}
	if inline {
		call.inlineSent, call.inlineAt = true, report.elapsed
	}
	if !returned {
		return false
	}
	// A task that fails before its first job report also has a card here, if a
	// cancel closed it.
	if failed && call.closedCard != nil {
		card := call.closedCard.Snapshot()
		setOMPFailureText(card, update.RawOutput)
		a.activeToolCalls[callID] = card
	}
	call.returned, call.closedCard = true, nil
	return false
}

// olderThanInlineSent identifies the call's return among reports with inline
// results. The return is the first one that OMP makes, so a report that is older
// than the one already sent is the return.
func (c *ompCall) olderThanInlineSent(report ompJobReport) bool {
	return c.inlineSent && report.elapsed < c.inlineAt
}

// ownsReport reports whether a job report on a reused call ID may reach the
// current card. Only a result of the current tool can. Any other report may come
// from the job of an earlier launch.
func (c *ompCall) ownsReport(report ompJobReport, result bool) bool {
	return result && (c.tool == "" || c.tool == report.kind)
}

// ompCallResult reports whether an update is certainly the call's own result,
// and whether that result is a failure. A job report repeats the job's state in
// the tool status, so a status that contradicts it belongs to the call.
func ompCallResult(status *acp.ToolCallStatus, report ompJobReport, reported bool) (returned, failed bool) {
	if status == nil {
		return false, false
	}
	switch *status {
	case acp.ToolCallStatusCompleted:
		return !reported || report.state != streams.RunStateCompleted, false
	case acp.ToolCallStatusFailed:
		jobFailed := report.state == streams.RunStateFailed || report.state == streams.RunStateInterrupted
		failed = report.callFailed || !jobFailed
		return failed, failed
	default:
		return false, false
	}
}

// setOMPFailureText puts a failed call's error on a subagent card, whose
// content is not taken from the raw output.
func setOMPFailureText(card *streams.NormalizedPayload, rawOutput any) {
	if card.SubagentTask() == nil {
		return
	}
	output, _ := rawOutput.(map[string]any)
	if text := ompResultText(output); text != "" {
		card.SubagentTask().ResultText = text
	}
}

// ompCardOutput returns the output that a card stores. A failed task can list its
// inline results in the text and again in the details. The second copy is left
// out if it would push the output over the size limit of a generic card, because
// the limit would then remove the error.
func (a *Adapter) ompCardOutput(status string, rawOutput any) any {
	if status != toolStatusError || !a.tracksOMPJobs() {
		return rawOutput
	}
	report, _ := readOMPJobReport(rawOutput)
	if report.kind != ompJobTask || !report.inlineResults || streams.ToolValueFits(rawOutput) {
		return rawOutput
	}
	output := maps.Clone(rawOutput.(map[string]any))
	details := maps.Clone(output["details"].(map[string]any))
	details["results"] = map[string]any{"truncated": true}
	output["details"] = details
	return output
}

// observe applies a report and returns the job to publish, if it changed. Only a
// running report creates a job. The first final state wins, including one that
// arrived before the running report.
func (c *ompCall) observe(
	callID, sessionID string, report ompJobReport, receivedAt time.Time,
) *streams.WorkloadRunObservation {
	if report.state.IsTerminal() {
		outcome := ompJobOutcome{report: report, receivedAt: receivedAt}
		if c.job != nil {
			return c.settle(outcome)
		}
		if c.earlyOutcome == nil {
			c.earlyOutcome = &outcome
		}
		return nil
	}
	if c.job != nil {
		if c.job.State != streams.RunStateUnknown {
			return nil
		}
		c.job.State = streams.RunStateRunning
		return c.snapshot()
	}
	c.job = c.newJob(callID, sessionID, report.kind)
	if c.earlyOutcome != nil {
		outcome := *c.earlyOutcome
		c.earlyOutcome = nil
		return c.settle(outcome)
	}
	return c.snapshot()
}

func (c *ompCall) newJob(callID, sessionID, kind string) *streams.WorkloadRunObservation {
	id, startedAt := uuid.NewString(), c.startedAt
	job := &streams.WorkloadRunObservation{
		SessionID:    sessionID,
		WorkID:       id,
		RunID:        id,
		Kind:         streams.WorkloadKindShell,
		State:        streams.RunStateRunning,
		SourceCallID: callID,
		StartedAt:    &startedAt,
		Capabilities: streams.InspectionOnlyWorkloadCapabilities(),
	}
	switch kind {
	case ompJobTask:
		job.Kind, job.Title = streams.WorkloadKindSubagent, c.taskTitle
		return job
	case ompJobEval:
		job.Title = c.evalTitle
	default:
		job.Title, job.Command = ompFirstLine(c.command), c.command
	}
	if job.Title == "" {
		job.Title = kind
	}
	job.Capabilities.Output = "snapshot"
	return job
}

func (c *ompCall) settle(outcome ompJobOutcome) *streams.WorkloadRunObservation {
	if c.job.State.IsTerminal() {
		return nil
	}
	c.job.State = outcome.report.state
	settled := c.snapshot()
	// A settled job is never reported again, so its command can be released.
	c.command, c.job.Command = "", ""
	settled.FinishedAt = &outcome.receivedAt
	if c.job.Kind == streams.WorkloadKindShell {
		settled.ExitCode = outcome.report.exitCode
		settled.Output = outcome.report.output
		settled.OutputTruncated = outcome.report.truncated
	}
	return settled
}

func (c *ompCall) snapshot() *streams.WorkloadRunObservation {
	job := *c.job
	return &job
}

func (c *ompCall) event(sessionID string, job *streams.WorkloadRunObservation) *AgentEvent {
	return &AgentEvent{
		Type:             streams.EventTypeBackgroundWorkUpdated,
		SessionID:        sessionID,
		PromptGeneration: c.promptGeneration,
		BackgroundWork:   job,
	}
}

// hasUnsettledOMPWorkLocked reports whether background work may still run inside
// the OMP process. Work that OMP stopped reporting on counts, because nothing
// shows that it ended.
func (a *Adapter) hasUnsettledOMPWorkLocked() bool {
	for _, call := range a.ompCalls {
		if call.work.running {
			return true
		}
	}
	return false
}

// keepOMPCardLocked keeps the content of a card that closes with its prompt, so
// that a failure already on its way can still be stored.
func (a *Adapter) keepOMPCardLocked(callID string, card *streams.NormalizedPayload) {
	call := a.ompCalls[callID]
	if call != nil && !call.returned && (call.background || call.tool == ompJobTask) {
		call.closedCard = card
	}
}

// closeOMPCardsAfterCancel closes the open cards behind the updates already
// received, so that a result among them decides its card. The step can finish
// after the wait.
func (a *Adapter) closeOMPCardsAfterCancel(ctx context.Context, sessionID string, turn *promptTurnState) {
	closed := make(chan struct{})
	if !a.queueForPromptTurn(sessionID, turn, notifWork{sync: closed, afterBarrier: func() {
		a.cancelActiveToolCalls(sessionID)
	}}) {
		return
	}
	select {
	case <-closed:
	case <-ctx.Done():
	case <-a.lifetimeCtx.Done():
	case <-time.After(updateQueueDrainTimeout):
	}
}

// closeOMPCardsAfterFailure closes the cards that a failed prompt left open. It
// runs on the update worker.
func (a *Adapter) closeOMPCardsAfterFailure(sessionID string, turn *promptTurnState) {
	if !a.tracksOMPJobs() {
		return
	}
	a.promptTurnMu.Lock()
	a.mu.RLock()
	replaced := a.promptTurnReplacedLocked(sessionID, turn)
	a.mu.RUnlock()
	a.promptTurnMu.Unlock()
	if !replaced {
		a.cancelPromptEndToolCalls(sessionID)
	}
}

// promptTurnReplacedLocked reports whether a later prompt or session is open. Its
// cards must stay open, and its own end closes any that are left from the turn.
// A prompt can also lose its turn to a resume of the same session, which leaves
// its cards open without a prompt. Callers hold promptTurnMu and mu.
func (a *Adapter) promptTurnReplacedLocked(sessionID string, turn *promptTurnState) bool {
	return (a.promptTurn != nil && a.promptTurn != turn) || a.sessionID != sessionID
}

// queueForPromptTurn queues work in the same step that checks that no later
// prompt or session is open, so no update of a later one can be ahead of it. It
// skips the work otherwise, or if the queue is full. The end of the open prompt
// closes the remaining cards in either case.
func (a *Adapter) queueForPromptTurn(sessionID string, turn *promptTurnState, work notifWork) bool {
	a.promptTurnMu.Lock()
	defer a.promptTurnMu.Unlock()
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.promptTurnReplacedLocked(sessionID, turn) {
		return false
	}
	select {
	case a.notifQueue <- work:
		return true
	default:
		a.logger.Warn("update queue is full; open OMP cards close when the prompt ends",
			zap.String("session_id", sessionID))
		return false
	}
}

// tracksOMPJobs reports whether the tracker is active for this agent.
func (a *Adapter) tracksOMPJobs() bool {
	return a.agentID == ompAgentID && a.backgroundWorkEnabled
}

// armOMPGraceIfIdle starts a new grace period if jobs are running and no prompt
// is open. Callers hold promptTurnMu, so that releasing the turn and starting
// the period are one step for expireOMPGrace. mu is taken after promptTurnMu.
func (a *Adapter) armOMPGraceIfIdle() {
	if a.promptTurn != nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed {
		return
	}
	for _, call := range a.ompCalls {
		if call.job != nil && call.job.State == streams.RunStateRunning {
			a.stopOMPGraceLocked()
			a.ompGraceDeadline = time.Now().Add(ompJobGrace)
			a.ompGraceTimer = time.AfterFunc(ompJobGrace, a.expireOMPGrace)
			return
		}
	}
}

func (a *Adapter) stopOMPGraceLocked() {
	if a.ompGraceTimer != nil {
		a.ompGraceTimer.Stop()
		a.ompGraceTimer = nil
	}
}

// expireOMPGrace marks running jobs unknown. It runs behind updates already
// received, so a prompt can have opened or a new grace period started since.
func (a *Adapter) expireOMPGrace() {
	a.syncNotifQueueThen(func() {
		for _, event := range a.expireOMPJobs() {
			a.sendUpdate(event)
		}
	})
}

func (a *Adapter) expireOMPJobs() []AgentEvent {
	a.promptTurnMu.Lock()
	defer a.promptTurnMu.Unlock()
	if a.promptTurn != nil {
		return nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed || time.Now().Before(a.ompGraceDeadline) {
		return nil
	}
	var events []AgentEvent
	for _, call := range a.ompCalls {
		if call.job != nil && call.job.State == streams.RunStateRunning {
			call.job.State = streams.RunStateUnknown
			events = append(events, *call.event(a.sessionID, call.snapshot()))
		}
	}
	return events
}

// retireOMPJobsLocked forgets every call with its open card and returns an
// unknown report for each unfinished job, addressed to the session that will
// still accept it. A job that is already unknown is reported again because its
// last report may have been fenced off by the transition.
func (a *Adapter) retireOMPJobsLocked(eventSessionID string) []AgentEvent {
	a.stopOMPGraceLocked()
	var events []AgentEvent
	for callID, call := range a.ompCalls {
		delete(a.activeToolCalls, callID)
		if call.job != nil && !call.job.State.IsTerminal() {
			call.job.State = streams.RunStateUnknown
			events = append(events, *call.event(eventSessionID, call.snapshot()))
		}
	}
	clear(a.ompCalls)
	return events
}

// closeOMPJobsLocked reports unfinished jobs before the adapter stops sending.
func (a *Adapter) closeOMPJobsLocked() {
	for _, event := range a.retireOMPJobsLocked(a.sessionID) {
		if !a.sendUpdateLocked(event) {
			a.logger.Warn("could not report an unfinished OMP job at close",
				zap.String("work_id", event.BackgroundWork.WorkID))
		}
	}
}

func readOMPJobReport(rawOutput any) (ompJobReport, bool) {
	output, _ := rawOutput.(map[string]any)
	details, _ := output["details"].(map[string]any)
	async, _ := details["async"].(map[string]any)
	state, known := ompJobStates[ompText(async, "state")]
	report := ompJobReport{kind: ompText(async, "type"), state: state}
	switch report.kind {
	case ompJobBash, ompJobEval, ompJobTask:
	default:
		return ompJobReport{}, false
	}
	if !known || ompText(async, "jobId") == "" {
		return ompJobReport{}, false
	}
	results, _ := details["results"].([]any)
	report.inlineResults = len(results) > 0
	report.callFailed = output["isError"] == true
	report.elapsed, _ = details["totalDurationMs"].(float64)
	if state.IsTerminal() && report.kind != ompJobTask {
		report.output, report.truncated = ompJobOutput(output, details)
		if report.kind == ompJobBash {
			report.exitCode = ompExitCode(details)
		}
	}
	return report, true
}

// ompResultText returns the text of a tool result.
func ompResultText(output map[string]any) string {
	var parts []string
	blocks, _ := output["content"].([]any)
	for _, block := range blocks {
		if fields, _ := block.(map[string]any); ompText(fields, "type") == contentTypeText {
			parts = append(parts, ompText(fields, contentTypeText))
		}
	}
	return strings.ToValidUTF8(strings.Join(parts, "\n"), "\uFFFD")
}

// ompJobOutput returns the end of a job's result text and whether OMP or this
// limit shortened it.
func ompJobOutput(output, details map[string]any) (string, bool) {
	text := ompResultText(output)
	meta, _ := details["meta"].(map[string]any)
	limits, _ := meta["limits"].(map[string]any)
	truncated := ompPresent(meta["truncation"]) || ompPresent(limits["columnTruncated"]) ||
		details["outputIncomplete"] == true || ompSummarized(meta) || ompCut(details)
	if len(text) <= ompOutputLimit {
		return text, truncated
	}
	start := len(text) - ompOutputLimit
	for !utf8.RuneStart(text[start]) {
		start++
	}
	return strings.Clone(text[start:]), true
}

func ompPresent(value any) bool { return value != nil && value != false }

// ompSummarized reports whether an OMP output filter replaced the text with a
// shorter one.
func ompSummarized(meta map[string]any) bool {
	minimized, _ := meta["minimized"].(map[string]any)
	before, _ := minimized["inputBytes"].(float64)
	after, _ := minimized["outputBytes"].(float64)
	return after < before
}

// ompCut reports whether OMP's Spotlight experiment cut the text. A held-out
// result keeps its full text but records the size it would have had.
func ompCut(details map[string]any) bool {
	spotlight, _ := details["spotlight"].(map[string]any)
	before, _ := spotlight["inChars"].(float64)
	after, _ := spotlight["outChars"].(float64)
	return after < before && spotlight["holdout"] != true
}

func ompExitCode(details map[string]any) *int {
	value, ok := details["exitCode"].(float64)
	if !ok || value != math.Trunc(value) || math.Abs(value) > math.MaxInt32 {
		return nil
	}
	code := int(value)
	return &code
}

func ompText(fields map[string]any, key string) string {
	text, _ := fields[key].(string)
	return text
}

func ompFirstLine(text string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	return strings.TrimSpace(line)
}

func ompEvalTitle(input map[string]any) string {
	if title := ompFirstLine(ompText(input, "title")); title != "" {
		return title
	}
	language, line := ompText(input, "language"), ompFirstLine(ompText(input, "code"))
	if language == "" || line == "" {
		return language + line
	}
	return language + ": " + line
}

// ompTaskTitle prefers OMP's own title. When that is only the tool name, it
// names the agent, provided every child uses the same one.
func ompTaskTitle(input map[string]any, title string) string {
	title = ompFirstLine(title)
	if title != "" && title != ompJobTask {
		return title
	}
	shared := ompText(input, "agent")
	tasks, _ := input["tasks"].([]any)
	for _, task := range tasks {
		fields, _ := task.(map[string]any)
		agent := ompText(fields, "agent")
		if agent == "" || (shared != "" && agent != shared) {
			return ompJobTask
		}
		shared = agent
	}
	if shared == "" {
		return ompJobTask
	}
	return shared
}
