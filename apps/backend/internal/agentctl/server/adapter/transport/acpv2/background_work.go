package acpv2

import (
	"encoding/json"
	"reflect"
	"strings"
	"time"

	wire "github.com/coder/acp-go-sdk/experimental/v2"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

const claudeShellAgentID = "claude-acp"

type backgroundWorkKey struct {
	session wire.SessionID
	kind    streams.WorkloadKind
	id      string
}

type backgroundWorkRecord struct {
	listed      bool
	observation streams.WorkloadRunObservation
	origin      promptIdentity
}

func (a *Adapter) projectBackgroundSnapshot(
	state *projection, session wire.SessionID, update *wire.StateUpdate, batch *eventBatch,
) {
	if !a.cfg.AgentBackgroundWorkEnabled || update == nil {
		return
	}
	items, present := update.Background.Get()
	if !present {
		a.markBackgroundUnknown(state, session, batch)
		return
	}
	seen := make(map[backgroundWorkKey]struct{}, len(items))
	for _, item := range items {
		key, ok := backgroundWorkKeyFor(session, item)
		if !ok {
			continue
		}
		seen[key] = struct{}{}
		a.projectBackgroundRecord(state, key, true, batch)
	}
	for key, record := range state.backgroundWork {
		if key.session != session || !record.listed {
			continue
		}
		if _, ok := seen[key]; !ok {
			a.projectBackgroundRecord(state, key, false, batch)
		}
	}
}

func backgroundWorkKeyFor(session wire.SessionID, item wire.BackgroundWork) (backgroundWorkKey, bool) {
	switch item.Type {
	case "terminal":
		if item.TerminalID != nil {
			return backgroundWorkKey{session: session, kind: streams.WorkloadKindShell, id: string(*item.TerminalID)}, true
		}
	case "subagent":
		if item.SessionID != nil {
			return backgroundWorkKey{session: session, kind: streams.WorkloadKindSubagent, id: string(*item.SessionID)}, true
		}
	}
	return backgroundWorkKey{}, false
}

func (a *Adapter) markBackgroundUnknown(state *projection, session wire.SessionID, batch *eventBatch) {
	for key, record := range state.backgroundWork {
		if key.session == session && record.listed {
			a.projectBackgroundRecord(state, key, false, batch)
		}
	}
}

func (a *Adapter) projectBackgroundRecord(
	state *projection, key backgroundWorkKey, listed bool, batch *eventBatch,
) {
	if state.backgroundWork == nil {
		state.backgroundWork = make(map[backgroundWorkKey]backgroundWorkRecord)
	}
	previous, exists := state.backgroundWork[key]
	next := a.backgroundObservation(state, key, previous, exists, listed)
	origin := previous.origin
	if !origin.available() {
		origin = state.backgroundWorkOrigin(key)
	}
	changed := !exists || !reflect.DeepEqual(previous.observation, next) || previous.origin != origin
	state.backgroundWork[key] = backgroundWorkRecord{listed: listed, observation: next, origin: origin}
	if changed && batch != nil {
		event := streams.AgentEvent{
			Type: streams.EventTypeBackgroundWorkUpdated, SessionID: string(key.session), BackgroundWork: &next,
		}
		if origin.available() {
			event.PromptGeneration = origin.generation
			event.DeliverySubmissionID = origin.submissionID
		}
		batch.add(event)
	}
}

func (p *projection) backgroundWorkOrigin(key backgroundWorkKey) promptIdentity {
	switch key.kind {
	case streams.WorkloadKindShell:
		return p.terminals[entityID(key.session, "terminal:"+key.id)].origin
	case streams.WorkloadKindSubagent:
		return p.children[wire.SessionID(key.id)].origin
	default:
		return promptIdentity{}
	}
}

func (a *Adapter) backgroundObservation(
	state *projection, key backgroundWorkKey, previous backgroundWorkRecord, exists, listed bool,
) streams.WorkloadRunObservation {
	observation := streams.WorkloadRunObservation{
		SessionID: string(key.session), WorkID: entityID(key.session, string(key.kind)+":"+key.id),
		Kind: key.kind, State: streams.RunStateUnknown, Capabilities: a.backgroundWorkCapabilities(key.kind),
	}
	if exists {
		observation.RunID = previous.observation.RunID
		observation.Title = previous.observation.Title
		observation.Command = previous.observation.Command
		observation.OriginTurnID = previous.observation.OriginTurnID
		observation.SourceMessageID = previous.observation.SourceMessageID
		observation.SourceCallID = previous.observation.SourceCallID
		observation.ParentWorkID = previous.observation.ParentWorkID
		observation.StartedAt = previous.observation.StartedAt
		observation.FinishedAt = previous.observation.FinishedAt
		observation.Revision = previous.observation.Revision
		observation.ExitCode = previous.observation.ExitCode
		observation.Output = previous.observation.Output
		observation.OutputOffset = previous.observation.OutputOffset
		observation.OutputTruncated = previous.observation.OutputTruncated
	}
	stateObserved := false
	terminalEvidence := false
	switch key.kind {
	case streams.WorkloadKindShell:
		stateObserved = projectTerminalObservation(state, key, &observation)
		terminalEvidence = stateObserved
	case streams.WorkloadKindSubagent:
		stateObserved = projectSubagentObservation(state, key, &observation)
	}
	switch {
	case exists && previous.observation.State.IsTerminal() && !terminalEvidence:
		observation.State = previous.observation.State
	case !listed && !terminalEvidence:
		observation.State = streams.RunStateUnknown
	case stateObserved:
		// Provider evidence is authoritative, including an explicit unknown
		// child state while it remains in the root's background list.
	default:
		observation.State = streams.RunStateRunning
	}
	if observation.State.IsTerminal() && observation.FinishedAt == nil {
		finished := time.Now().UTC()
		observation.FinishedAt = &finished
	}
	a.applyShellStopCapability(state, key, listed, &observation)
	return observation
}

func projectTerminalObservation(state *projection, key backgroundWorkKey, observation *streams.WorkloadRunObservation) bool {
	terminal, ok := state.terminals[entityID(key.session, "terminal:"+key.id)]
	if !ok {
		if observation.Title == "" {
			observation.Title = "Terminal"
		}
		if observation.SourceCallID == "" {
			observation.SourceCallID = entityID(key.session, "terminal:"+key.id)
		}
		return false
	}
	if terminal.command != "" {
		observation.Command = terminal.command
	}
	switch description := terminalLaunchDescription(state, terminal.sourceCallID); {
	case description != "":
		observation.Title = description
	case observation.Command != "":
		observation.Title = observation.Command
	case observation.Title == "":
		observation.Title = "Terminal"
	}
	if terminal.sourceCallID != "" {
		observation.SourceCallID = terminal.sourceCallID
	} else if observation.SourceCallID == "" {
		observation.SourceCallID = entityID(key.session, "terminal:"+key.id)
	}
	observation.Output = terminal.output
	observation.OutputTruncated = terminal.truncated
	if exit, ok := terminal.exit.Get(); ok {
		observation.State = terminalRunState(exit)
		if exit.ExitCode != nil {
			code := int(*exit.ExitCode)
			observation.ExitCode = &code
		}
		return true
	}
	return false
}

// terminalLaunchDescription reads the merged description from the bound
// launch call. The command remains separate for details and copy.
func terminalLaunchDescription(state *projection, sourceCallID string) string {
	if state == nil || sourceCallID == "" {
		return ""
	}
	tool, ok := state.tools[sourceCallID]
	if !ok {
		return ""
	}
	raw, ok := tool.RawInput.Get()
	if !ok || len(raw) == 0 {
		return ""
	}
	var input struct {
		Description string `json:"description"`
	}
	if json.Unmarshal(raw, &input) != nil {
		return ""
	}
	return strings.TrimSpace(input.Description)
}

func terminalRunState(exit wire.TerminalExitStatus) streams.RunState {
	if exit.ExitCode != nil {
		if *exit.ExitCode == 0 {
			return streams.RunStateCompleted
		}
		return streams.RunStateFailed
	}
	if exit.Signal != nil {
		return streams.RunStateInterrupted
	}
	return streams.RunStateEnded
}

func projectSubagentObservation(state *projection, key backgroundWorkKey, observation *streams.WorkloadRunObservation) bool {
	childID := wire.SessionID(key.id)
	child, ok := state.subagents[childID]
	stateObserved := false
	if !ok {
		observation.Title = "Subagent"
	} else {
		if title, present := child.update.Title.Get(); present && title != "" {
			observation.Title = title
		} else if description, present := child.update.Description.Get(); present && description != "" {
			observation.Title = description
		}
		if childState, present := child.update.State.Get(); present {
			observation.State = subagentRunState(childState)
			stateObserved = true
		}
	}
	childReference := state.children[childID]
	if childReference.hasLaunchReference && childReference.toolCallID != "" {
		observation.SourceCallID = childReference.toolCallID
	}
	return stateObserved
}

func subagentRunState(state wire.StateUpdate) streams.RunState {
	switch state.State {
	case wire.StateRunning:
		return streams.RunStateRunning
	case wire.StateRequiresAction:
		return streams.RunStateWaiting
	case wire.StateIdle:
		if hasBackgroundWork(state) {
			return streams.RunStateRunning
		}
		if cancelledWithoutBackground(state) {
			return streams.RunStateInterrupted
		}
		return streams.RunStateUnknown
	default:
		return streams.RunStateUnknown
	}
}

func (a *Adapter) backgroundWorkCapabilities(kind streams.WorkloadKind) streams.WorkloadCapabilities {
	output := "none"
	if kind == streams.WorkloadKindShell {
		output = "snapshot"
	}
	capabilities := streams.WorkloadCapabilities{Discovery: "snapshot", Output: output, Transcript: true}
	if kind == streams.WorkloadKindShell && a != nil && a.cfg != nil &&
		a.cfg.AgentID == claudeShellAgentID {
		capabilities.Actions = map[streams.WorkloadActionKind]streams.ActionCapability{
			streams.WorkloadActionStop: {
				Supported: false, Available: false,
				Reason: string(streams.ActionReasonUnsupported),
			},
		}
	}
	return capabilities
}

// applyShellStopCapability declares Stop only for a Claude shell whose
// terminal advertised capabilities.cancel while listed and not exited.
func (a *Adapter) applyShellStopCapability(
	state *projection, key backgroundWorkKey, listed bool,
	observation *streams.WorkloadRunObservation,
) {
	if observation == nil || key.kind != streams.WorkloadKindShell ||
		a.cfg == nil || a.cfg.AgentID != claudeShellAgentID {
		return
	}
	terminal, ok := state.terminals[entityID(key.session, "terminal:"+key.id)]
	cancelable := ok && terminal.cancelCapable
	ended := ok && terminal.exit.IsSet()
	available := cancelable && listed && !ended &&
		streams.WorkloadActionableState(observation.State)
	capability := streams.ActionCapability{Supported: cancelable, Available: available}
	switch {
	case !capability.Supported:
		capability.Reason = string(streams.ActionReasonUnsupported)
	case !capability.Available:
		capability.Reason = string(streams.ActionReasonNotRunning)
	}
	if observation.Capabilities.Actions == nil {
		observation.Capabilities.Actions = make(map[streams.WorkloadActionKind]streams.ActionCapability)
	}
	observation.Capabilities.Actions[streams.WorkloadActionStop] = capability
}

func (a *Adapter) projectBackgroundEntityUpdate(
	state *projection, session wire.SessionID, notification wire.UpdateSessionNotification, batch *eventBatch,
) {
	if !a.cfg.AgentBackgroundWorkEnabled {
		return
	}
	var key backgroundWorkKey
	switch update := notification.Update.Value.(type) {
	case *wire.TerminalUpdate:
		key = backgroundWorkKey{session: session, kind: streams.WorkloadKindShell, id: string(update.TerminalID)}
	case *wire.TerminalOutputChunk:
		key = backgroundWorkKey{session: session, kind: streams.WorkloadKindShell, id: string(update.TerminalID)}
	case *wire.SubagentUpdate:
		key = backgroundWorkKey{session: session, kind: streams.WorkloadKindSubagent, id: string(update.SessionID)}
	case *wire.ToolCallUpdate:
		if content, present := update.Content.Get(); present {
			a.projectBackgroundToolReferences(state, session, content, batch)
		}
		return
	case *wire.ToolCallContentChunk:
		a.projectBackgroundToolReferences(state, session, []wire.ToolCallContent{update.Content}, batch)
		return
	default:
		return
	}
	record, ok := state.backgroundWork[key]
	if ok || a.exitedBeforeListing(state, key) {
		a.projectBackgroundRecord(state, key, record.listed, batch)
	}
}

// exitedBeforeListing reports a launched Claude shell whose terminal exited
// while no background list named it. Its launch already created a job.
func (a *Adapter) exitedBeforeListing(state *projection, key backgroundWorkKey) bool {
	if a.cfg.AgentID != claudeShellAgentID || key.kind != streams.WorkloadKindShell {
		return false
	}
	terminal, ok := state.terminals[entityID(key.session, "terminal:"+key.id)]
	if !ok || !terminal.exit.IsSet() {
		return false
	}
	payload := state.toolPayloads[terminal.sourceCallID]
	if payload == nil {
		return false
	}
	work := payload.BackgroundWork()
	return work != nil && work.Kind == streams.BackgroundWorkKindShell && work.Detached && !work.Ended
}

func (a *Adapter) projectBackgroundToolReferences(
	state *projection, session wire.SessionID, content []wire.ToolCallContent, batch *eventBatch,
) {
	seen := make(map[backgroundWorkKey]struct{}, len(content))
	for _, item := range content {
		var keys []backgroundWorkKey
		if item.TerminalID != nil {
			keys = append(keys, backgroundWorkKey{session: session, kind: streams.WorkloadKindShell, id: string(*item.TerminalID)})
		}
		if item.SessionID != nil {
			keys = append(keys, backgroundWorkKey{session: session, kind: streams.WorkloadKindSubagent, id: string(*item.SessionID)})
		}
		for _, key := range keys {
			if _, duplicate := seen[key]; duplicate {
				continue
			}
			seen[key] = struct{}{}
			if record, ok := state.backgroundWork[key]; ok {
				a.projectBackgroundRecord(state, key, record.listed, batch)
			}
		}
	}
}

func (p *projection) mergeBackgroundWork(previous map[backgroundWorkKey]backgroundWorkRecord) {
	if len(previous) == 0 {
		return
	}
	if p.backgroundWork == nil {
		p.backgroundWork = make(map[backgroundWorkKey]backgroundWorkRecord, len(previous))
	}
	for key, record := range previous {
		current, exists := p.backgroundWork[key]
		if !exists {
			p.backgroundWork[key] = record
			continue
		}
		if !current.origin.available() && record.origin.available() {
			current.origin = record.origin
			p.backgroundWork[key] = current
		}
	}
}

// An omitted list or an unsupported entry cannot certify that no work remains.
func completeBackgroundList(update *wire.StateUpdate) bool {
	items, ok := update.Background.Get()
	if !ok {
		return false
	}
	for _, item := range items {
		key, valid := backgroundWorkKeyFor("", item)
		if !valid || key.id == "" {
			return false
		}
	}
	return true
}

func (a *Adapter) backgroundActivity() string {
	if !a.cfg.AgentBackgroundWorkEnabled || a.cfg.AgentID != claudeShellAgentID {
		return ""
	}
	if !a.state.backgroundComplete {
		return streams.BackgroundActivityUnknown
	}
	activity := streams.BackgroundActivityEmpty
	for key, work := range a.state.backgroundWork {
		if key.session != a.session || !work.listed {
			continue
		}
		if work.observation.State == streams.RunStateRunning {
			return streams.BackgroundActivityActive
		}
		if !work.observation.State.IsTerminal() {
			activity = streams.BackgroundActivityUnknown
		}
	}
	return activity
}

func (a *Adapter) addBackgroundActivity(data map[string]any) {
	if activity := a.backgroundActivity(); activity != "" {
		data[streams.BackgroundActivityMetadata] = activity
		a.state.backgroundReported = activity
	}
}

// An idle report can change aggregate evidence without a job delta or a turn.
func (a *Adapter) emitBackgroundEvidenceWithoutDelta(batch *eventBatch, start int) {
	activity := a.backgroundActivity()
	reported := a.state.backgroundReported
	if activity == "" || activity == reported || (reported == "" && activity == streams.BackgroundActivityUnknown) {
		return
	}
	for _, event := range batch.events[start:] {
		if event.SessionID == string(a.session) &&
			(event.Type == streams.EventTypeBackgroundWorkUpdated || event.Data[streams.BackgroundActivityMetadata] == activity) {
			return
		}
	}
	batch.add(streams.AgentEvent{
		Type: streams.EventTypeBackgroundWorkUpdated, SessionID: string(a.session),
		Data: map[string]any{streams.BackgroundActivityMetadata: activity},
	})
	a.state.backgroundReported = activity
}

// Compute the aggregate after projecting every delta from this notification.
func (a *Adapter) stampBackgroundActivity(batch *eventBatch, start int) {
	for i := start; i < len(batch.events); i++ {
		e := &batch.events[i]
		if e.Type == streams.EventTypeBackgroundWorkUpdated && e.SessionID == string(a.session) {
			if e.Data == nil {
				e.Data = map[string]any{}
			}
			a.addBackgroundActivity(e.Data)
		}
	}
}

// A fresh adapter has no saved background inventory. Send only exit evidence
// from the resumed root, without replaying command text or terminal output.
func (a *Adapter) projectReplayShellExits(batch *eventBatch) {
	const batchSize = 256
	prefix := entityID(a.session, "terminal:")
	exits := make(map[string]streams.ReplayShellExit)
	flush := func() {
		batch.add(streams.AgentEvent{Type: streams.EventTypeBackgroundWorkUpdated, SessionID: string(a.session), ReplayShellExits: exits})
		exits = make(map[string]streams.ReplayShellExit)
	}
	for key, terminal := range a.state.terminals {
		id, root := strings.CutPrefix(key, prefix)
		exit, ok := terminal.exit.Get()
		if !root || id == "" || !ok || (exit.ExitCode == nil && exit.Signal == nil) {
			continue
		}
		result := streams.ReplayShellExit{State: terminalRunState(exit)}
		if exit.ExitCode != nil {
			code := int(*exit.ExitCode)
			result.ExitCode = &code
		}
		exits[entityID(a.session, "shell:"+id)] = result
		if len(exits) == batchSize {
			flush()
		}
	}
	if len(exits) > 0 {
		flush()
	}
}
