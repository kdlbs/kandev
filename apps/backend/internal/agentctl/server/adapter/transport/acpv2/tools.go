package acpv2

import (
	"cmp"
	"encoding/base64"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	acp "github.com/coder/acp-go-sdk"
	wire "github.com/coder/acp-go-sdk/experimental/v2"
	legacy "github.com/kandev/kandev/internal/agentctl/server/adapter/transport/acp"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/common/acpcompat"
)

const (
	toolStatusRunning   = "running"
	toolStatusCompleted = "completed"
	toolStatusError     = "error"
	toolStatusCancelled = "cancelled"
	toolLocationPathKey = "path"

	v2OperationAdd    = "add"
	v2OperationMove   = "move"
	v2OperationDelete = "delete"
	v2OperationModify = "modify"
	v2OperationCopy   = "copy"
)

func applyPatch[T any](previous *acp.Optional[T], patch acp.Optional[T]) {
	if patch.IsSet() {
		*previous = patch
	}
}

func (a *Adapter) projectMCPStartupWarning(
	session wire.SessionID, update *wire.ToolCallUpdate, event *streams.AgentEvent,
) bool {
	if update == nil || event == nil {
		return false
	}
	id := string(update.ToolCallID)
	title, _ := update.Title.Get()
	kind, _ := update.Kind.Get()
	status, _ := update.Status.Get()
	if !acpcompat.IsCodexMCPStartupReport(a.cfg.AgentID, id, title, kind, status) {
		return false
	}
	var details []string
	if content, ok := update.Content.Get(); ok {
		for _, item := range content {
			if item.Content != nil && item.Content.Text != nil && strings.TrimSpace(*item.Content.Text) != "" {
				details = append(details, *item.Content.Text)
			}
		}
	}
	message := streams.SanitizeProviderMessage(strings.Join(details, "\n"))
	if message == "" {
		message = streams.SanitizeProviderMessage(title)
	}
	event.Type = streams.EventTypeMCPStartupWarning
	event.ToolCallID = id
	event.Text = message
	return true
}

func applyToolPatch(previous *wire.ToolCallUpdate, patch wire.ToolCallUpdate) (bool, bool) {
	applyPatch(&previous.Name, patch.Name)
	applyPatch(&previous.Title, patch.Title)
	applyPatch(&previous.Kind, patch.Kind)
	applyPatch(&previous.Status, patch.Status)
	applyPatch(&previous.RawOutput, patch.RawOutput)
	applyPatch(&previous.Capabilities, patch.Capabilities)
	applyPatch(&previous.Meta, patch.Meta)
	incomingTargets := toolUpdateTargets(patch.RawInput, patch.Locations)
	if len(incomingTargets) > 1 && patch.RawInput.IsSet() && !patch.RawInput.IsNull() {
		patch.RawInput = acp.OptionalValue(json.RawMessage("{}"))
	}
	applyPatch(&previous.Content, patch.Content)
	conflict := toolTargetsConflict(
		toolUpdateTargets(previous.RawInput, previous.Locations),
		incomingTargets,
	)
	if conflict {
		replaceRawInputOnConflict(previous, patch)
		if !patch.Content.IsSet() {
			previous.Content = acp.OptionalNull[[]wire.ToolCallContent]()
		}
		if patch.Locations.IsSet() {
			applyPatch(&previous.Locations, patch.Locations)
		} else if !locationsMatchTargets(previous.Locations, incomingTargets) {
			previous.Locations = acp.OptionalNull[[]wire.ToolCallLocation]()
		}
		return true, true
	}
	rawInputCleared := patch.RawInput.IsSet() && patch.RawInput.IsNull()
	contentCleared := patch.Content.IsSet() && patch.Content.IsNull()
	locationsCleared := patch.Locations.IsSet() && patch.Locations.IsNull()
	if rawInputCleared && !patch.Content.IsSet() {
		previous.Content = acp.OptionalNull[[]wire.ToolCallContent]()
	}
	mergeToolRawInput(&previous.RawInput, patch.RawInput)
	applyPatch(&previous.Locations, patch.Locations)
	return false, rawInputCleared || contentCleared || locationsCleared
}

var toolRawInputPathKeys = [...]string{
	"Path", "path", "TargetFile", "target_file", "file_path", "filePath",
}

func toolUpdateTargets(
	rawInput acp.Optional[json.RawMessage], locations acp.Optional[[]wire.ToolCallLocation],
) map[string]struct{} {
	targets := make(map[string]struct{})
	for path := range rawInputTargets(rawInput) {
		targets[path] = struct{}{}
	}
	for path := range locationTargets(locations) {
		targets[path] = struct{}{}
	}
	return targets
}

func rawInputTargets(rawInput acp.Optional[json.RawMessage]) map[string]struct{} {
	targets := make(map[string]struct{})
	if !rawInput.IsSet() || rawInput.IsNull() {
		return targets
	}
	raw, ok := rawInput.Get()
	if !ok || len(raw) == 0 {
		return targets
	}
	var input map[string]json.RawMessage
	if err := json.Unmarshal(raw, &input); err != nil || input == nil {
		return targets
	}
	for _, key := range toolRawInputPathKeys {
		value, exists := input[key]
		if !exists || len(value) == 0 {
			continue
		}
		var path string
		if err := json.Unmarshal(value, &path); err == nil && path != "" {
			targets[path] = struct{}{}
		}
	}
	return targets
}

func locationTargets(locations acp.Optional[[]wire.ToolCallLocation]) map[string]struct{} {
	targets := make(map[string]struct{})
	if !locations.IsSet() || locations.IsNull() {
		return targets
	}
	list, ok := locations.Get()
	if !ok {
		return targets
	}
	for _, location := range list {
		if location.Path != "" {
			targets[location.Path] = struct{}{}
		}
	}
	return targets
}

func toolTargetsConflict(previous, incoming map[string]struct{}) bool {
	if len(incoming) == 0 {
		return false
	}
	if len(incoming) > 1 {
		return true
	}
	if len(previous) == 0 {
		return false
	}
	if len(previous) > 1 {
		return true
	}
	for path := range incoming {
		_, found := previous[path]
		return !found
	}
	return true
}

func replaceRawInputOnConflict(previous *wire.ToolCallUpdate, patch wire.ToolCallUpdate) {
	if patch.RawInput.IsSet() {
		previous.RawInput = patch.RawInput
		return
	}
	previous.RawInput = acp.OptionalValue(json.RawMessage("{}"))
}

func locationsMatchTargets(
	locations acp.Optional[[]wire.ToolCallLocation], targets map[string]struct{},
) bool {
	if !locations.IsSet() || locations.IsNull() {
		return true
	}
	list, ok := locations.Get()
	if !ok {
		return true
	}
	for _, location := range list {
		if location.Path == "" {
			continue
		}
		if _, found := targets[location.Path]; !found {
			return false
		}
	}
	return true
}

func mergeToolRawInput(previous *acp.Optional[json.RawMessage], patch acp.Optional[json.RawMessage]) {
	if !patch.IsSet() {
		return
	}
	if patch.IsNull() {
		*previous = patch
		return
	}
	incomingRaw, ok := patch.Get()
	if !ok || len(incomingRaw) == 0 {
		*previous = patch
		return
	}
	var incoming map[string]json.RawMessage
	if err := json.Unmarshal(incomingRaw, &incoming); err != nil || incoming == nil {
		*previous = patch
		return
	}
	merged := make(map[string]json.RawMessage)
	if oldRaw, ok := previous.Get(); ok && len(oldRaw) > 0 {
		var old map[string]json.RawMessage
		if err := json.Unmarshal(oldRaw, &old); err == nil {
			for key, value := range old {
				merged[key] = value
			}
		}
	}
	for key, value := range incoming {
		merged[key] = value
	}
	encoded, err := json.Marshal(merged)
	if err != nil {
		*previous = patch
		return
	}
	*previous = acp.OptionalValue(json.RawMessage(encoded))
}

func mergeV2RetainedFileEvidence(payload *streams.NormalizedPayload, retained *streams.ModifyFilePayload) {
	if payload == nil || retained == nil {
		return
	}
	current := payload.ModifyFile()
	if current == nil {
		return
	}
	base := streams.CloneModifyFilePayload(retained)
	if base == nil {
		return
	}
	if groups := v2PayloadMutationGroups(current); len(groups) > 0 {
		streams.ApplyModifyFileSnapshot(base, groups)
	}
	base.Omitted = base.Omitted || current.Omitted
	if current.Error != "" {
		base.Error = current.Error
	}
	*current = *base
}

func v2PayloadMutationGroups(mf *streams.ModifyFilePayload) []streams.FileMutationGroup {
	if mf == nil || len(mf.Mutations) == 0 {
		return nil
	}
	order := make([]string, 0, len(mf.Mutations))
	grouped := make(map[string][]streams.FileMutation, len(mf.Mutations))
	for _, mutation := range mf.Mutations {
		target := mutation.FilePath
		if target == "" {
			target = mf.FilePath
		}
		if target == "" {
			continue
		}
		if _, seen := grouped[target]; !seen {
			order = append(order, target)
		}
		grouped[target] = append(grouped[target], mutation)
	}
	groups := make([]streams.FileMutationGroup, 0, len(order))
	for _, target := range order {
		groups = append(groups, streams.FileMutationGroup{Path: target, Mutations: grouped[target]})
	}
	return groups
}

func captureV2ToolFileEvidence(state *projection, id string, mf *streams.ModifyFilePayload) {
	if state == nil || id == "" {
		return
	}
	if mf == nil || mf.FilePath == "" || len(mf.Mutations) == 0 {
		if state.toolFileEvidence != nil {
			delete(state.toolFileEvidence, id)
		}
		return
	}
	if state.toolFileEvidence == nil {
		state.toolFileEvidence = make(map[string]*streams.ModifyFilePayload)
	}
	state.toolFileEvidence[id] = streams.CloneModifyFilePayload(mf)
}

type mcpCallState struct {
	generation   uint64
	submissionID string
	retired      bool
}

func (a *Adapter) projectTool(
	state *projection, session wire.SessionID, patch wire.ToolCallUpdate,
	chunk *wire.ToolCallContent, event *streams.AgentEvent, live bool,
) bool {
	if patch.ToolCallID == "" {
		return false
	}
	id := entityID(session, patch.ToolCallID)
	if call, ok := state.mcpCalls[id]; ok {
		if call.retired {
			return false
		}
		if call.generation != event.PromptGeneration {
			if event.PromptGeneration != 0 || call.generation == 0 {
				return false
			}
			event.PromptGeneration = call.generation
			event.DeliverySubmissionID = call.submissionID
		}
	}
	old, known := state.tools[id]
	if known && toolRestarts(old, patch) {
		dropRetainedImages(&old)
	}
	conflict, evidenceCleared := applyToolPatch(&old, patch)
	old.ToolCallID = patch.ToolCallID
	content, _ := old.Content.Get()
	if chunk != nil {
		content = append(slices.Clone(content), *chunk)
		old.Content = acp.OptionalValue(content)
	}
	if state.tools == nil {
		state.tools = make(map[string]wire.ToolCallUpdate)
	}
	if conflict {
		if state.toolInputConflicts == nil {
			state.toolInputConflicts = make(map[string]bool)
		}
		state.toolInputConflicts[id] = true
	}
	if evidenceCleared && state.toolFileEvidence != nil {
		delete(state.toolFileEvidence, id)
	}
	state.tools[id] = old
	for _, item := range content {
		if item.SessionID != nil {
			state.bindChild(*item.SessionID, session, id, promptIdentityFromEvent(event), true)
		}
		if item.TerminalID != nil {
			state.bindTerminal(session, *item.TerminalID, id, promptIdentityFromEvent(event))
		}
	}
	if !live {
		a.projectToolPayload(old, content, id, state, string(session))
		return false
	}
	a.setToolEvent(event, old, patch, content, id, known, state, string(session))
	if event.NormalizedPayload != nil && event.NormalizedPayload.IsMCPTool() {
		if state.mcpCalls == nil {
			state.mcpCalls = make(map[string]mcpCallState)
		}
		retired := isFinalToolStatus(event.ToolStatus)
		state.mcpCalls[id] = mcpCallState{
			generation: event.PromptGeneration, submissionID: event.DeliverySubmissionID, retired: retired,
		}
		if retired {
			delete(state.tools, id)
		}
	}
	if a.turn != nil {
		a.turn.trackToolCall(openToolCall{session: session, id: patch.ToolCallID}, known, event.ToolStatus)
	}
	return true
}

type projectedV2ToolPayload struct {
	payload    *streams.NormalizedPayload
	normalizer *legacy.Normalizer
	output     any
	toolName   string
	title      string
	status     string
	hasStatus  bool
}

func (a *Adapter) projectToolPayload(
	tool wire.ToolCallUpdate, content []wire.ToolCallContent, id string, state *projection, session string,
) projectedV2ToolPayload {
	name, _ := tool.Name.Get()
	title, _ := tool.Title.Get()
	kind, _ := tool.Kind.Get()
	status, hasStatus := tool.Status.Get()
	locations, _ := tool.Locations.Get()
	rawInput, _ := tool.RawInput.Get()
	rawOutput, _ := tool.RawOutput.Get()
	meta, _ := tool.Meta.Get()
	var input, metadata map[string]any
	var output any
	_ = json.Unmarshal(rawInput, &input)
	_ = json.Unmarshal(rawOutput, &output)
	_ = json.Unmarshal(meta, &metadata)
	toolName := resolveV2ToolName(kind, name, metadata)
	args := map[string]any{
		"title": title, "kind": kind, "raw_input": input, "_meta": metadata,
	}
	if len(locations) != 0 {
		locationArgs := make([]map[string]any, len(locations))
		for i, location := range locations {
			locationArgs[i] = map[string]any{toolLocationPathKey: location.Path}
			if location.Line != nil {
				locationArgs[i]["line"] = *location.Line
			}
		}
		args["locations"] = locationArgs
	}
	normalizer := legacy.NewNormalizer(a.cfg.AgentID)
	payload, output := legacy.InterpretMCP(a.cfg.AgentID, name, metadata, input, output, state.trustedMCP[session])
	if payload != nil {
		return projectedV2ToolPayload{payload: payload, normalizer: normalizer, output: output, toolName: payload.Generic().Name, title: title, status: status, hasStatus: hasStatus}
	}
	payload = normalizer.NormalizeToolCall(toolName, args)
	payload.SetToolName(toolName)
	if shell := payload.ShellExec(); shell != nil && state != nil && id != "" {
		if previous := state.toolPayloads[id]; previous != nil {
			if prevShell := previous.ShellExec(); prevShell != nil &&
				prevShell.Command == shell.Command && prevShell.WorkDir == shell.WorkDir {
				shell.Output = cloneV2ShellOutput(prevShell.Output)
			}
		}
	}
	applyV2ToolContents(payload, content, state, id)
	if state != nil && id != "" {
		mergeV2RetainedFileEvidence(payload, state.toolFileEvidence[id])
	}
	if state != nil && state.toolInputConflicts[id] {
		if mf := payload.ModifyFile(); mf != nil {
			mf.Omitted = true
		}
	}
	if statusFailedV2(status) {
		mf := payload.ModifyFile()
		streams.ClearModifyFileTotals(mf)
		if mf != nil {
			if text := v2ToolErrorText(output, content); text != "" {
				mf.Error = text
			}
		}
	}
	if state != nil && id != "" {
		captureV2ToolFileEvidence(state, id, payload.ModifyFile())
	}
	return projectedV2ToolPayload{
		payload: payload, normalizer: normalizer, output: output,
		toolName: toolName, title: title, status: status, hasStatus: hasStatus,
	}
}

func (a *Adapter) setToolEvent(
	event *streams.AgentEvent, tool, patch wire.ToolCallUpdate,
	content []wire.ToolCallContent, id string, known bool, state *projection, session string,
) {
	projected := a.projectToolPayload(tool, content, id, state, session)
	status := toolStatus(projected.status)
	statusMissing := !projected.hasStatus
	event.Type = toolEventType(known)
	event.ToolCallID, event.ToolName, event.ToolTitle = id, projected.toolName, projected.title
	event.NormalizedPayload = projected.payload
	for _, item := range content {
		if item.Content != nil {
			event.ToolCallContents = append(event.ToolCallContents, streams.ToolCallContentItem{
				Type: "content", Content: projectedContent(item.Content),
			})
		}
	}
	if shell := projected.payload.ShellExec(); shell != nil {
		recognized := projected.normalizer.NormalizeShellToolUpdate(
			projected.payload, wireToolMetaMap(patch.Meta), event.ToolCallContents, projected.output,
		)
		state.applyClaimedTerminal(shell, content, id, session)
		a.endFailedShellLaunch(projected.payload, status)
		recordToolPayload(state, id, projected.payload)
		if recognized && (statusMissing || status == "") {
			status, statusMissing = toolStatusRunning, false
		}
		status, statusMissing = applyShellExitStatus(shell, recognized, status, statusMissing)
	} else if projected.output != nil {
		projected.normalizer.NormalizeToolResult(projected.payload, projected.output)
	}
	event.ToolStatus, event.ToolStatusMissing = status, statusMissing
	event.ShellOutputEligible = shellOutputEligibleV2(patch, content, event)
}

// A rejected launch has no terminal that can report an exit later.
func (a *Adapter) endFailedShellLaunch(payload *streams.NormalizedPayload, status string) {
	if a.cfg.AgentID != claudeShellAgentID || status != toolStatusError {
		return
	}
	if work := payload.BackgroundWork(); work != nil && work.Kind == streams.BackgroundWorkKindShell && work.Detached {
		work.Ended = true
	}
}

func recordToolPayload(state *projection, id string, payload *streams.NormalizedPayload) {
	if state == nil || id == "" {
		return
	}
	if state.toolPayloads == nil {
		state.toolPayloads = make(map[string]*streams.NormalizedPayload)
	}
	state.toolPayloads[id] = payload.Snapshot()
}

func applyShellExitStatus(
	shell *streams.ShellExecPayload, recognized bool, status string, statusMissing bool,
) (string, bool) {
	if shell.Output == nil || shell.Output.ExitCode == nil || status == toolStatusCancelled {
		return status, statusMissing
	}
	if *shell.Output.ExitCode != 0 {
		status = toolStatusError
	} else if recognized && status != toolStatusError {
		status = toolStatusCompleted
	}
	return status, false
}

func resolveV2ToolName(kind, name string, meta map[string]any) string {
	if strings.TrimSpace(name) != "" {
		return strings.TrimSpace(name)
	}
	if meta != nil {
		if cc, ok := meta["claudeCode"].(map[string]any); ok {
			if toolName, _ := cc["toolName"].(string); strings.TrimSpace(toolName) != "" {
				return strings.TrimSpace(toolName)
			}
		}
	}
	return kind
}

func statusFailedV2(status string) bool {
	switch status {
	case "failed", toolStatusError, "errored", toolStatusCancelled, "interrupted":
		return true
	default:
		return false
	}
}

func v2ToolErrorText(output any, content []wire.ToolCallContent) string {
	if output != nil {
		if values, ok := output.(map[string]any); ok {
			if text, _ := values["error"].(string); strings.TrimSpace(text) != "" {
				return strings.TrimSpace(text)
			}
		}
		if text, ok := output.(string); ok && strings.TrimSpace(text) != "" {
			return strings.TrimSpace(text)
		}
	}
	for _, item := range content {
		if item.Content == nil {
			continue
		}
		block := projectedContent(item.Content)
		if block.Type == "text" && strings.TrimSpace(block.Text) != "" {
			return strings.TrimSpace(block.Text)
		}
	}
	return ""
}

type v2DiffContent struct {
	Changes []v2DiffChange `json:"changes"`
	Patch   *v2DiffPatch   `json:"patch"`
}

type v2DiffChange struct {
	Operation string `json:"operation"`
	Path      string `json:"path"`
	OldPath   string `json:"oldPath"`
}

type v2DiffPatch struct {
	Format string `json:"format"`
	Text   string `json:"text"`
}

func applyV2ToolContents(payload *streams.NormalizedPayload, content []wire.ToolCallContent, state *projection, toolID string) {
	if payload == nil || payload.Kind() != streams.ToolKindModifyFile {
		return
	}
	mf := payload.ModifyFile()
	if mf == nil {
		return
	}
	order, grouped, ambiguous := collectV2Mutations(content)
	if state != nil && toolID != "" {
		order = stableV2FileOrder(order, state, toolID)
	}
	groups := buildV2MutationGroups(order, grouped)
	if ambiguous {
		mf.Omitted = true
	}
	if len(groups) > 0 {
		streams.ApplyModifyFileSnapshot(mf, groups)
	}
}

func collectV2Mutations(
	content []wire.ToolCallContent,
) ([]string, map[string][]streams.FileMutation, bool) {
	order := make([]string, 0)
	grouped := make(map[string][]streams.FileMutation)
	ambiguous := false
	for _, item := range content {
		appendV2DiffContent(item, &order, grouped, &ambiguous)
	}
	return order, grouped, ambiguous
}

func appendV2DiffContent(
	item wire.ToolCallContent, order *[]string, grouped map[string][]streams.FileMutation, ambiguous *bool,
) {
	if item.Type != "diff" || len(item.Raw) == 0 {
		return
	}
	var diff v2DiffContent
	if err := json.Unmarshal(item.Raw, &diff); err != nil {
		*ambiguous = true
		return
	}
	sections := v2PatchSections(diff.Patch)
	for _, change := range diff.Changes {
		mutation, path, skip, bodyOmitted := v2ChangeMutation(change, diff.Patch, sections)
		*ambiguous = *ambiguous || bodyOmitted
		if skip {
			continue
		}
		if _, seen := grouped[path]; !seen {
			*order = append(*order, path)
		}
		grouped[path] = append(grouped[path], mutation)
	}
}

func buildV2MutationGroups(order []string, grouped map[string][]streams.FileMutation) []streams.FileMutationGroup {
	groups := make([]streams.FileMutationGroup, 0, len(order))
	for _, path := range order {
		mutations := grouped[path]
		if len(mutations) > 1 {
			for index := range mutations {
				mutations[index].WithholdTotals()
			}
		}
		groups = append(groups, streams.FileMutationGroup{Path: path, Mutations: mutations})
	}
	return groups
}

func stableV2FileOrder(current []string, state *projection, toolID string) []string {
	if state.toolFileOrders == nil {
		state.toolFileOrders = make(map[string][]string)
	}
	present := make(map[string]bool, len(current))
	for _, path := range current {
		present[path] = true
	}
	order := make([]string, 0, len(current))
	seen := make(map[string]bool, len(current))
	for _, path := range state.toolFileOrders[toolID] {
		if present[path] && !seen[path] {
			seen[path] = true
			order = append(order, path)
		}
	}
	for _, path := range current {
		if !seen[path] {
			seen[path] = true
			order = append(order, path)
		}
	}
	state.toolFileOrders[toolID] = order
	return order
}

func v2ChangeMutation(change v2DiffChange, patch *v2DiffPatch, sections map[string]string) (streams.FileMutation, string, bool, bool) {
	mutation, source, ok := v2BaseMutation(change)
	if !ok {
		return streams.FileMutation{}, "", true, true
	}
	patchProvided := patch != nil && patch.Format == "git_patch" && strings.TrimSpace(patch.Text) != ""
	section := v2SectionForChange(sections, change)
	if patchProvided && section == "" {
		return mutation, source, false, true
	}
	applyV2MutationSection(&mutation, section)
	return mutation, source, false, false
}

func v2BaseMutation(change v2DiffChange) (streams.FileMutation, string, bool) {
	if change.Path == "" || (change.Operation == v2OperationMove && change.OldPath == "") {
		return streams.FileMutation{}, "", false
	}
	source := change.Path
	if change.Operation == v2OperationMove {
		source = change.OldPath
	}
	mutation := streams.FileMutation{FilePath: source}
	switch change.Operation {
	case v2OperationAdd:
		mutation.Type = streams.MutationCreate
	case v2OperationDelete:
		mutation.Type = streams.MutationDelete
	case v2OperationModify:
		mutation.Type = streams.MutationPatch
	case v2OperationMove:
		mutation.Type = streams.MutationRename
		mutation.NewPath = change.Path
	case v2OperationCopy:
		mutation.Type = streams.MutationCreate
		mutation.FilePath = change.Path
		source = change.Path
	default:
		return streams.FileMutation{}, "", false
	}
	return mutation, source, true
}

func applyV2MutationSection(mutation *streams.FileMutation, section string) {
	if section == "" {
		return
	}
	mutation.SetDiff(section, streams.ProviderDiffQuality(section))
	if mutation.Type == streams.MutationCreate {
		setV2AddedFileContent(mutation, section)
	}
	if mutation.DiffQuality() != streams.DiffQualityConfirmed {
		return
	}
	if additions, deletions, ok := streams.CountDiffLines(section); ok {
		mutation.SetCounts(additions, deletions)
	}
}

func setV2AddedFileContent(mutation *streams.FileMutation, section string) {
	content, ok := extractAddedFileContent(section)
	if !ok {
		return
	}
	mutation.Content = content
	count := streams.CountContentLines(content)
	mutation.LineCount = &count
}

func v2PatchSections(patch *v2DiffPatch) map[string]string {
	if patch == nil || patch.Format != "git_patch" || strings.TrimSpace(patch.Text) == "" {
		return nil
	}
	sections := make(map[string]string)
	ambiguous := make(map[string]bool)
	lines := strings.SplitAfter(strings.ReplaceAll(patch.Text, "\r\n", "\n"), "\n")
	var current strings.Builder
	var oldPath, newPath string
	haveEndpoints := false
	flush := func() {
		if current.Len() == 0 || !haveEndpoints {
			current.Reset()
			haveEndpoints = false
			return
		}
		text := strings.TrimRight(current.String(), "\n")
		addV2Section(sections, ambiguous, v2SectionKey(oldPath, newPath), text)
		current.Reset()
		haveEndpoints = false
	}
	for _, line := range lines {
		if strings.HasPrefix(line, "diff --git ") {
			flush()
			oldPath, newPath, haveEndpoints = gitHeaderEndpoints(
				strings.TrimSpace(strings.TrimPrefix(line, "diff --git ")),
			)
		}
		current.WriteString(line)
	}
	flush()
	return sections
}

func v2SectionKey(oldPath, newPath string) string {
	if oldPath == newPath {
		return oldPath
	}
	return oldPath + "\x00" + newPath
}

func addV2Section(sections map[string]string, ambiguous map[string]bool, key, text string) {
	if key == "" || ambiguous[key] {
		return
	}
	if existing, exists := sections[key]; exists {
		if existing != text {
			delete(sections, key)
			ambiguous[key] = true
		}
		return
	}
	sections[key] = text
}

func gitHeaderEndpoints(rest string) (string, string, bool) {
	rawPaths, ok := parseGitHeaderPaths(strings.TrimSpace(rest))
	if !ok || len(rawPaths) != 2 {
		return "", "", false
	}
	oldPath := cleanGitHeaderPath(rawPaths[0])
	newPath := cleanGitHeaderPath(rawPaths[1])
	if oldPath == "" && newPath == "" {
		return "", "", false
	}
	return oldPath, newPath, true
}

func parseGitHeaderPaths(rest string) ([]string, bool) {
	if rest == "" {
		return nil, false
	}
	switch {
	case rest[0] == '"':
		return parseQuotedFirstHeaderPaths(rest)
	case strings.Contains(rest, "\""):
		return parseQuotedSecondHeaderPaths(rest)
	case strings.HasPrefix(rest, "a/") || strings.HasPrefix(rest, "b/"):
		return splitPrefixedHeaderPaths(rest)
	default:
		return parsePlainHeaderPaths(rest)
	}
}

func parseQuotedFirstHeaderPaths(rest string) ([]string, bool) {
	first, remainder, ok := consumeQuotedHeaderPath(rest)
	if !ok {
		return nil, false
	}
	remainder = strings.TrimSpace(remainder)
	if remainder == "" {
		return nil, false
	}
	if remainder[0] == '"' {
		second, tail, ok := consumeQuotedHeaderPath(remainder)
		if !ok || strings.TrimSpace(tail) != "" {
			return nil, false
		}
		return []string{first, second}, true
	}
	if strings.ContainsAny(remainder, "\" \t") {
		return nil, false
	}
	return []string{first, remainder}, true
}

func parseQuotedSecondHeaderPaths(rest string) ([]string, bool) {
	index := strings.Index(rest, " \"")
	if index <= 0 {
		return nil, false
	}
	first := rest[:index]
	second, tail, ok := consumeQuotedHeaderPath(rest[index+1:])
	if !ok || strings.TrimSpace(tail) != "" || strings.ContainsAny(first, "\" \t") {
		return nil, false
	}
	return []string{first, second}, true
}

func parsePlainHeaderPaths(rest string) ([]string, bool) {
	fields := strings.Fields(rest)
	if len(fields) == 2 {
		return fields, true
	}
	if len(fields) > 2 {
		if half, ok := identicalSpaceSeparated(rest); ok {
			return []string{half, half}, true
		}
	}
	return nil, false
}

func consumeQuotedHeaderPath(input string) (string, string, bool) {
	if input == "" || input[0] != '"' {
		return "", input, false
	}
	for index := 1; index < len(input); index++ {
		switch input[index] {
		case '\\':
			index++
		case '"':
			decoded, err := strconv.Unquote(input[:index+1])
			if err != nil {
				return "", input, false
			}
			return decoded, input[index+1:], true
		}
	}
	return "", input, false
}

func splitPrefixedHeaderPaths(rest string) ([]string, bool) {
	var matches [][2]string
	for offset := 0; offset < len(rest); {
		found := strings.Index(rest[offset:], " b/")
		if found < 0 {
			break
		}
		index := offset + found
		oldRaw, newRaw := rest[:index], rest[index+1:]
		if strings.HasPrefix(oldRaw, "a/") && strings.HasPrefix(newRaw, "b/") {
			oldPath := strings.TrimPrefix(oldRaw, "a/")
			newPath := strings.TrimPrefix(newRaw, "b/")
			if oldPath != "" && newPath != "" {
				matches = append(matches, [2]string{oldPath, newPath})
			}
		}
		offset = index + 1
	}
	if len(matches) == 1 {
		return []string{matches[0][0], matches[0][1]}, true
	}
	var equalMatches [][2]string
	for _, match := range matches {
		if match[0] == match[1] {
			equalMatches = append(equalMatches, match)
		}
	}
	if len(equalMatches) == 1 {
		return []string{equalMatches[0][0], equalMatches[0][1]}, true
	}
	return nil, false
}

func identicalSpaceSeparated(rest string) (string, bool) {
	if len(rest) < 3 || len(rest)%2 == 0 || rest[len(rest)/2] != ' ' {
		return "", false
	}
	left := rest[:len(rest)/2]
	right := rest[len(rest)/2+1:]
	if left == "" || left != right {
		return "", false
	}
	return left, true
}

func cleanGitHeaderPath(raw string) string {
	if raw == "" || raw == "/dev/null" {
		return ""
	}
	switch {
	case strings.HasPrefix(raw, "a/"):
		raw = raw[2:]
	case strings.HasPrefix(raw, "b/"):
		raw = raw[2:]
	}
	if raw == "" || raw == "/dev/null" {
		return ""
	}
	return raw
}

func v2SectionForChange(sections map[string]string, change v2DiffChange) string {
	if len(sections) == 0 {
		return ""
	}
	if change.Operation == v2OperationMove {
		if change.OldPath == "" || change.Path == "" {
			return ""
		}
		return sections[v2SectionKey(change.OldPath, change.Path)]
	}
	if change.Path != "" {
		if section, ok := sections[change.Path]; ok {
			return section
		}
	}
	if change.OldPath != "" {
		if section, ok := sections[change.OldPath]; ok {
			return section
		}
	}
	return ""
}

func extractAddedFileContent(section string) (string, bool) {
	return streams.CompleteAddedFileContent(section)
}

func projectedContent(block *wire.ContentBlock) *streams.ContentBlock {
	return &streams.ContentBlock{
		Type: block.Type, Text: valueOrZero(block.Text), Data: valueOrZero(block.Data),
		MimeType: valueOrZero(block.MIMEType), URI: valueOrZero(block.URI), Name: valueOrZero(block.Name),
		Title: valueOrZero(block.Title), Description: valueOrZero(block.Description),
	}
}

func toolStatus(status string) string {
	switch status {
	case "in_progress":
		return toolStatusRunning
	case toolStatusCompleted:
		return toolStatusCompleted
	case "failed":
		return toolStatusError
	case toolStatusCancelled:
		return toolStatusCancelled
	case "pending":
		return "started"
	default:
		return ""
	}
}

func toolEventType(known bool) string {
	if known {
		return streams.EventTypeToolUpdate
	}
	return streams.EventTypeToolCall
}

func (p *projection) bindChild(session, parent wire.SessionID, toolCallID string, origin promptIdentity, launchReference bool) {
	if p.children == nil {
		p.children = make(map[wire.SessionID]childReference)
	}
	previous := p.children[session]
	if !previous.hasLaunchReference && toolCallID != "" {
		previous.parent = parent
		previous.toolCallID = toolCallID
		previous.hasLaunchReference = launchReference
	}
	if !previous.frozen && origin.available() {
		previous.origin = origin
		previous.frozen = true
	}
	p.children[session] = previous
}

func (p *projection) bindTerminal(
	session wire.SessionID, terminal wire.TerminalID, sourceCallID string, origin promptIdentity,
) {
	if p.terminals == nil {
		p.terminals = make(map[string]terminalState)
	}
	id := entityID(session, "terminal:"+string(terminal))
	state := p.terminals[id]
	if state.sourceCallID == "" {
		state.sourceCallID = sourceCallID
	}
	if !state.originFrozen && origin.available() {
		state.origin = origin
		state.originFrozen = true
	}
	p.terminals[id] = state
}

func (p *projection) projectSubagent(parent wire.SessionID, update *wire.SubagentUpdate, event *streams.AgentEvent, live bool) bool {
	if update.SessionID == "" || update.SessionID == parent || string(update.SessionID) == event.SessionID {
		return false
	}
	child, known := p.children[update.SessionID]
	id := child.toolCallID
	if !known {
		id = entityID(parent, "subagent:"+string(update.SessionID))
		origin := promptIdentityFromEvent(event)
		key := backgroundWorkKey{session: parent, kind: streams.WorkloadKindSubagent, id: string(update.SessionID)}
		if _, listedBeforeEntity := p.backgroundWork[key]; listedBeforeEntity {
			origin = promptIdentity{}
		}
		p.bindChild(update.SessionID, parent, id, origin, false)
	}
	if p.subagents == nil {
		p.subagents = make(map[wire.SessionID]subagentProjection)
	}
	stored := p.subagents[update.SessionID]
	snapshot := stored.update
	applyPatch(&snapshot.Title, update.Title)
	applyPatch(&snapshot.Description, update.Description)
	applyPatch(&snapshot.State, update.State)
	stored.update = snapshot
	p.subagents[update.SessionID] = stored
	if !live {
		return false
	}
	title, _ := snapshot.Title.Get()
	description, _ := snapshot.Description.Get()
	status, _ := snapshot.State.Get()
	event.Type, event.ToolCallID, event.ToolName, event.ToolTitle = toolEventType(known), id, "Task", title
	payload := streams.NewSubagentTask(title, cmp.Or(stored.prompt, description), "")
	payload.SubagentTask().ChildSessionID = string(update.SessionID)
	payload.SubagentTask().ResultText = stored.result
	event.NormalizedPayload = payload
	switch status.State {
	case wire.StateIdle:
		event.ToolStatus = idleSubagentToolStatus(status)
		event.ToolStatusMissing = event.ToolStatus == ""
	case wire.StateRunning:
		event.ToolStatus = toolStatusRunning
	default:
		event.ToolStatusMissing = true
	}
	return true
}

// idleSubagentToolStatus keeps a cancelled child from reading as successful.
// An absent background field is unknown, so no status is claimed ("").
func idleSubagentToolStatus(state wire.StateUpdate) string {
	if !cancelledState(state) {
		return toolStatusCompleted
	}
	if hasBackgroundWork(state) {
		return toolStatusRunning
	}
	if cancelledWithoutBackground(state) {
		return toolStatusCancelled
	}
	return ""
}

func cancelledState(state wire.StateUpdate) bool {
	reason, ok := state.StopReason.Get()
	return ok && reason == wire.StopReasonCancelled
}

func hasBackgroundWork(state wire.StateUpdate) bool {
	background, present := state.Background.Get()
	return present && len(background) != 0
}

// cancelledWithoutBackground requires the background field to be reported
// empty: an absent field does not prove that no work remains.
func cancelledWithoutBackground(state wire.StateUpdate) bool {
	background, present := state.Background.Get()
	return cancelledState(state) && present && len(background) == 0
}

type terminalState struct {
	command, cwd, output, sourceCallID string
	exit                               acp.Optional[wire.TerminalExitStatus]
	truncated                          bool
	observed                           bool
	// standalone marks a terminal that was published as its own entry.
	standalone    bool
	cancelCapable bool
	origin        promptIdentity
	originFrozen  bool
}

func decodeTerminalOutput(encoded string) string {
	decoded, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return ""
	}
	return string(decoded)
}

func (p *projection) projectTerminal(
	session wire.SessionID, update wire.TerminalUpdate, chunk string, event *streams.AgentEvent, live bool,
) bool {
	const maxTerminalOutput = 64 << 10
	id := entityID(session, "terminal:"+string(update.TerminalID))
	old := p.terminals[id]
	known := old.observed
	if !old.originFrozen && !old.observed && old.sourceCallID == "" {
		key := backgroundWorkKey{session: session, kind: streams.WorkloadKindShell, id: string(update.TerminalID)}
		if _, listedBeforeEntity := p.backgroundWork[key]; !listedBeforeEntity {
			if origin := promptIdentityFromEvent(event); origin.available() {
				old.origin = origin
				old.originFrozen = true
			}
		}
	}
	old.observed = true
	if update.Cwd.IsSet() {
		old.cwd, _ = update.Cwd.Get()
	}
	if update.Command.IsSet() {
		old.command, _ = update.Command.Get()
	}
	if update.Output.IsSet() {
		output, _ := update.Output.Get()
		old.output, old.truncated = decodeTerminalOutput(output.Data), false
	}
	old.output += decodeTerminalOutput(chunk)
	if len(old.output) > maxTerminalOutput {
		old.output = old.output[len(old.output)-maxTerminalOutput:]
		old.truncated = true
	}
	applyPatch(&old.exit, update.ExitStatus)
	if update.Capabilities.IsSet() {
		if update.Capabilities.IsNull() {
			old.cancelCapable = false
		} else if capabilities, ok := update.Capabilities.Get(); ok {
			old.cancelCapable = capabilities.Cancel != nil
		} else {
			old.cancelCapable = false
		}
	}
	if p.terminals == nil {
		p.terminals = make(map[string]terminalState)
	}
	p.terminals[id] = old
	if !live {
		return false
	}
	event.Type, event.ToolCallID, event.ToolName, event.ToolTitle = toolEventType(known), id, "terminal", old.command
	event.ToolStatus = toolStatusRunning
	payload := streams.NewShellExec(old.command, old.cwd, "", 0, false)
	payload.ShellExec().Output = &streams.ShellExecOutput{Stdout: old.output, Truncated: old.truncated}
	if exit, ok := old.exit.Get(); ok {
		event.ToolStatus = toolStatusCompleted
		if exit.ExitCode != nil {
			code := int(*exit.ExitCode)
			payload.ShellExec().Output.ExitCode = &code
		}
	}
	event.NormalizedPayload = payload
	return true
}
