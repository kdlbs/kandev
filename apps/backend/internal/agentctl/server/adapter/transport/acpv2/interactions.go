package acpv2

import (
	"context"
	"encoding/json"
	"slices"

	acp "github.com/coder/acp-go-sdk"
	wire "github.com/coder/acp-go-sdk/experimental/v2"
	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"go.uber.org/zap"
)

// interactionScope owns agent-started permission and form callbacks for one
// live root notification cycle while no foreground promptTurn exists.
type interactionScope struct {
	root   wire.SessionID
	ctx    context.Context
	cancel context.CancelFunc
	// blocked rejects new callbacks for this cycle after an explicit Cancel
	// until its terminal idle state retires the scope.
	blocked bool
	// interaction records that a validated provider callback was dispatched for
	// this cycle. Ordinary prompts stay queued from then until idle settlement.
	interaction bool
	// unlisted marks a blocked child scope whose subagent left the root list.
	// It keeps the block if the subagent is listed again before the next prompt.
	unlisted bool
}

// interactionOwner is the active foreground prompt turn, the live unsolicited
// root scope, or the scope of the listed background subagent child. Its context
// is cancelled when the owner ends.
type interactionOwner struct {
	turn  *promptTurn
	scope *interactionScope
	child wire.SessionID
	root  wire.SessionID
	ctx   context.Context
}

type permissionHandlerResult struct {
	response *types.PermissionResponse
	err      error
}

type elicitationHandlerResult struct {
	response *types.UserInputResponse
	err      error
}

func (a *Adapter) requestPermission(ctx context.Context, request wire.RequestPermissionRequest) (wire.RequestPermissionResponse, error) {
	result := wire.RequestPermissionResponse{Outcome: wire.CancelledPermission()}
	a.mu.Lock()
	owner := a.interactionOwnerLocked(request.SessionID)
	handler := a.approval
	if owner == nil || handler == nil {
		a.mu.Unlock()
		a.logInteractionRefused("permission", owner)
		return result, nil
	}
	normalized, err := permissionRequest(owner.root, request)
	if err != nil {
		a.mu.Unlock()
		return result, err
	}
	normalized.Background = owner.child != ""
	normalized.ParentToolCallID = a.state.children[request.SessionID].toolCallID
	// A validated request dispatched to its configured handler is unsolicited
	// foreground activity. Record it under the adapter lock before the handler
	// can lazily start a Kandev turn while persisting the request. A background
	// permission opens no turn, so it leaves nothing for an idle to settle.
	if owner.scope != nil && owner.child == "" {
		a.state.unsolicitedActivity = true
		a.state.unsolicitedOtherActivity = true
		owner.scope.interaction = true
	}
	a.mu.Unlock()
	if !a.interactionOwnerStillLive(owner) {
		a.logInteractionCancelled("permission", "stale_owner")
		return result, nil
	}

	handlerCtx, cancel := context.WithTimeout(ctx, a.cfg.GetPermissionTimeout())
	defer cancel()
	unlink := context.AfterFunc(owner.ctx, cancel)
	defer unlink()
	results := make(chan permissionHandlerResult, 1)
	go func() {
		response, err := handler(handlerCtx, normalized)
		results <- permissionHandlerResult{response: response, err: err}
	}()

	var reply *types.PermissionResponse
	select {
	case outcome := <-results:
		reply, err = outcome.response, outcome.err
	case <-handlerCtx.Done():
		a.logInteractionCancelled("permission", interactionCancellationReason(ctx, owner.ctx, handlerCtx))
		return result, nil
	}
	if err != nil || ctx.Err() != nil || owner.ctx.Err() != nil || handlerCtx.Err() != nil {
		a.logInteractionCancelled("permission", interactionCancellationReason(ctx, owner.ctx, handlerCtx))
		return result, nil
	}
	if reply == nil || reply.Cancelled {
		return result, nil
	}
	if !a.interactionOwnerStillLive(owner) {
		a.logInteractionCancelled("permission", "stale_owner")
		return result, nil
	}
	for _, option := range normalized.Options {
		if option.OptionID == reply.OptionID {
			result.Outcome = wire.SelectedPermission(wire.PermissionOptionID(reply.OptionID))
			break
		}
	}
	return result, nil
}

// interactionOwnerLocked validates native identity with mu held.
func (a *Adapter) interactionOwnerLocked(session wire.SessionID) *interactionOwner {
	if !a.connectionAcceptsInteractionsLocked() {
		return nil
	}
	child := a.topLevelChildLocked(session)
	if scope := a.childScopes[child]; scope != nil {
		if scope.blocked || scope.ctx.Err() != nil {
			return nil
		}
		return &interactionOwner{scope: scope, child: child, root: scope.root, ctx: scope.ctx}
	}
	if a.turn != nil {
		return a.promptInteractionOwnerLocked(session, a.turn)
	}
	return a.scopeInteractionOwnerLocked(session)
}

func (a *Adapter) connectionAcceptsInteractionsLocked() bool {
	if a.blocked || a.ctx.Err() != nil || a.client == nil {
		return false
	}
	select {
	case <-a.client.Done():
		return false
	default:
		return true
	}
}

func (a *Adapter) knownInteractionSessionLocked(session, root wire.SessionID) bool {
	return session == root || a.state.children[session].toolCallID != ""
}

func (a *Adapter) promptInteractionOwnerLocked(session wire.SessionID, turn *promptTurn) *interactionOwner {
	if turn.terminal || turn.ctx.Err() != nil || !a.knownInteractionSessionLocked(session, turn.session) {
		return nil
	}
	return &interactionOwner{turn: turn, root: turn.session, ctx: turn.ctx}
}

func (a *Adapter) scopeInteractionOwnerLocked(session wire.SessionID) *interactionOwner {
	scope := a.scope
	if scope == nil || scope.blocked || scope.ctx.Err() != nil ||
		!a.knownInteractionSessionLocked(session, scope.root) {
		return nil
	}
	return &interactionOwner{scope: scope, root: scope.root, ctx: scope.ctx}
}

func (a *Adapter) interactionOwnerStillLive(owner *interactionOwner) bool {
	if owner == nil {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.connectionAcceptsInteractionsLocked() {
		return false
	}
	if owner.turn != nil {
		return a.turn == owner.turn && !owner.turn.terminal && owner.turn.ctx.Err() == nil
	}
	current := a.scope
	if owner.child != "" {
		current = a.childScopes[owner.child]
	}
	return owner.scope != nil && current == owner.scope && !owner.scope.blocked &&
		owner.scope.ctx.Err() == nil
}

func interactionCancellationReason(requestCtx, ownerCtx, handlerCtx context.Context) string {
	switch {
	case ownerCtx.Err() != nil:
		return "scope_cancelled"
	case requestCtx.Err() != nil:
		return "request_withdrawn"
	case handlerCtx.Err() == context.DeadlineExceeded:
		return "permission_timeout"
	case handlerCtx.Err() != nil:
		return "handler_cancelled"
	default:
		return string(wire.StopReasonCancelled)
	}
}

func (a *Adapter) logInteractionCancelled(kind, reason string) {
	if a == nil || a.log == nil {
		return
	}
	a.log.Debug("ACP v2 interaction cancelled",
		zap.String("interaction", kind), zap.String("reason", reason))
}

// logInteractionRefused records a request that no handler saw. The provider can
// report such a refusal to its model as a user decision.
func (a *Adapter) logInteractionRefused(kind string, owner *interactionOwner) {
	if a == nil || a.log == nil {
		return
	}
	reason := "no_live_owner"
	if owner != nil {
		reason = "no_handler"
	}
	a.log.Warn("ACP v2 interaction refused without a decision",
		zap.String("interaction", kind), zap.String("reason", reason))
}

func permissionRequest(root wire.SessionID, req wire.RequestPermissionRequest) (*types.PermissionRequest, error) {
	request := &types.PermissionRequest{SessionID: string(root), Title: req.Title}
	seen := make(map[wire.PermissionOptionID]bool)
	for _, option := range req.Options {
		if option.OptionID == "" || seen[option.OptionID] {
			return nil, acp.NewInvalidParams(nil)
		}
		seen[option.OptionID] = true
		switch option.Kind {
		case wire.PermissionAllowOnce, wire.PermissionAllowAlways, wire.PermissionRejectOnce, wire.PermissionRejectAlways:
			request.Options = append(request.Options, streams.PermissionOption{
				OptionID: string(option.OptionID), Name: option.Name, Kind: streams.PermissionOptionKind(option.Kind),
			})
		}
	}
	if len(request.Options) == 0 {
		return nil, acp.NewInvalidParams(nil)
	}
	if subject := req.Subject; subject != nil {
		switch subject.Type {
		case "tool_call":
			if tool := subject.ToolCall; tool != nil {
				request.ToolCallID = entityID(req.SessionID, tool.ToolCallID)
				if name, ok := tool.Name.Get(); ok && name != "" {
					request.ToolName = &name
				}
			}
		case "command":
			request.ActionType = string(streams.ActionTypeCommand)
			request.ActionDetails = map[string]any{"command": valueOrZero(subject.Command), "cwd": valueOrZero(subject.Cwd)}
			if subject.ToolCallID != nil {
				request.ToolCallID = entityID(req.SessionID, *subject.ToolCallID)
			}
		}
	}
	return request, nil
}

func (a *Adapter) createElicitation(ctx context.Context, req wire.CreateElicitationRequest) (wire.CreateElicitationResponse, error) {
	if req.Mode != wire.ElicitationModeForm || req.SessionID == nil || req.RequestedSchema == nil {
		return wire.CreateElicitationResponse{}, acp.NewInvalidParams(nil)
	}
	a.mu.Lock()
	owner := a.interactionOwnerLocked(*req.SessionID)
	handler := a.input
	if owner == nil || handler == nil {
		a.mu.Unlock()
		a.logInteractionRefused("elicitation", owner)
		return wire.CreateElicitationResponse{Action: wire.ElicitationCancel}, nil
	}
	questions, ok := projectQuestions(req.Message, req.RequestedSchema)
	if !ok {
		a.mu.Unlock()
		return wire.CreateElicitationResponse{Action: wire.ElicitationDecline}, nil
	}
	// Only a supported form dispatched to its handler marks unsolicited
	// foreground activity; invalid projections stay side-effect free. A form
	// opens a turn when none is active, including one from a background child.
	turnOwned := a.turn != nil
	if !turnOwned {
		a.state.unsolicitedActivity = true
		a.state.unsolicitedOtherActivity = true
		owner.scope.interaction = true
	}
	a.mu.Unlock()
	if !a.interactionOwnerStillLive(owner) {
		a.logInteractionCancelled("elicitation", "stale_owner")
		return wire.CreateElicitationResponse{Action: wire.ElicitationCancel}, nil
	}

	handlerCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	unlink := context.AfterFunc(owner.ctx, cancel)
	defer unlink()
	results := make(chan elicitationHandlerResult, 1)
	go func() {
		answer, err := handler(handlerCtx, &types.UserInputRequest{
			ThreadID: string(*req.SessionID), ItemID: uuid.NewString(), Questions: questions, ScopedCancellation: true,
			TurnOwned: turnOwned,
		})
		results <- elicitationHandlerResult{response: answer, err: err}
	}()

	var answer *types.UserInputResponse
	var err error
	select {
	case outcome := <-results:
		answer, err = outcome.response, outcome.err
	case <-handlerCtx.Done():
		a.logInteractionCancelled("elicitation", interactionCancellationReason(ctx, owner.ctx, handlerCtx))
		return wire.CreateElicitationResponse{Action: wire.ElicitationCancel}, nil
	}
	if err != nil || ctx.Err() != nil || owner.ctx.Err() != nil || handlerCtx.Err() != nil || answer == nil {
		if err != nil || ctx.Err() != nil || owner.ctx.Err() != nil || handlerCtx.Err() != nil {
			a.logInteractionCancelled("elicitation", interactionCancellationReason(ctx, owner.ctx, handlerCtx))
		}
		return wire.CreateElicitationResponse{Action: wire.ElicitationCancel}, nil
	}
	if !a.interactionOwnerStillLive(owner) {
		a.logInteractionCancelled("elicitation", "stale_owner")
		return wire.CreateElicitationResponse{Action: wire.ElicitationCancel}, nil
	}
	return projectAnswer(questions, answer), nil
}

func projectQuestions(prompt string, schema *wire.ElicitationSchema) ([]types.UserInputQuestion, bool) {
	if len(schema.Properties) == 0 || len(schema.Properties) > 4 {
		return nil, false
	}
	ids := make([]string, 0, len(schema.Properties))
	for id := range schema.Properties {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	questions := make([]types.UserInputQuestion, 0, len(ids))
	for _, id := range ids {
		field := schema.Properties[id]
		if field.Type != "string" {
			return nil, false
		}
		question, ok := projectStringQuestion(id, prompt, field.Raw)
		if !ok {
			return nil, false
		}
		questions = append(questions, question)
	}
	return questions, true
}

func projectStringQuestion(id, prompt string, raw json.RawMessage) (types.UserInputQuestion, bool) {
	var field struct {
		Title       string          `json:"title"`
		Description string          `json:"description"`
		Format      string          `json:"format"`
		Enum        []string        `json:"enum"`
		OneOf       json.RawMessage `json:"oneOf"`
		AnyOf       json.RawMessage `json:"anyOf"`
		MinLength   *int            `json:"minLength"`
		MaxLength   *int            `json:"maxLength"`
	}
	if id == "" || json.Unmarshal(raw, &field) != nil || field.Format != "" ||
		field.MinLength != nil || field.MaxLength != nil || len(field.OneOf) > 0 || len(field.AnyOf) > 0 ||
		len(field.Enum) == 1 || len(field.Enum) > 6 {
		return types.UserInputQuestion{}, false
	}
	question := types.UserInputQuestion{ID: id, Header: field.Title, Prompt: field.Description, IsOther: len(field.Enum) == 0}
	if question.Header == "" {
		question.Header = id
	}
	if question.Prompt == "" {
		question.Prompt = prompt
	}
	for _, option := range field.Enum {
		if option == "" || slices.ContainsFunc(question.Options, func(existing types.UserInputOption) bool { return existing.OptionID == option }) {
			return types.UserInputQuestion{}, false
		}
		question.Options = append(question.Options, types.UserInputOption{OptionID: option, Label: option})
	}
	return question, true
}

func projectAnswer(questions []types.UserInputQuestion, answer *types.UserInputResponse) wire.CreateElicitationResponse {
	cancel := wire.CreateElicitationResponse{Action: wire.ElicitationCancel}
	if answer.Rejected {
		return wire.CreateElicitationResponse{Action: wire.ElicitationDecline}
	}
	if len(answer.Answers) != len(questions) {
		return cancel
	}
	content := make(map[string]json.RawMessage, len(questions))
	for _, question := range questions {
		value, ok := answer.Answers[question.ID]
		if !ok || len(value.Attachments) > 0 {
			return cancel
		}
		text := value.CustomText
		if question.IsOther {
			if len(value.OptionIDs) != 0 || text == "" {
				return cancel
			}
		} else {
			if len(value.OptionIDs) != 1 || text != "" || !slices.ContainsFunc(question.Options, func(option types.UserInputOption) bool {
				return option.OptionID == value.OptionIDs[0]
			}) {
				return cancel
			}
			text = value.OptionIDs[0]
		}
		content[question.ID], _ = json.Marshal(text)
	}
	return wire.CreateElicitationResponse{Action: wire.ElicitationAccept, Content: content}
}
