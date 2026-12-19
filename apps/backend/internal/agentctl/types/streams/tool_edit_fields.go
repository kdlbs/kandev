package streams

type replacementInputState struct {
	oldText string
	newText string
}

func cloneReplacementInputState(src map[string]replacementInputState) map[string]replacementInputState {
	if src == nil {
		return nil
	}
	clone := make(map[string]replacementInputState, len(src))
	for target, state := range src {
		clone[target] = state
	}
	return clone
}

// MergeReplacementInput retains split old/new replacement fields per target so
// a later partial update can regenerate the complete replacement diff. Explicit
// empty values still replace the stored field because presence is tracked.
func (p *ModifyFilePayload) MergeReplacementInput(
	target, oldText string, hasOld bool, newText string, hasNew bool,
) (string, string) {
	if p == nil {
		return oldText, newText
	}
	if p.replacementInputs == nil {
		p.replacementInputs = make(map[string]replacementInputState)
	}
	state, ok := p.replacementInputs[target]
	if !ok && target != "" {
		if legacy, legacyOK := p.replacementInputs[""]; legacyOK && len(p.replacementInputs) == 1 {
			state = legacy
			delete(p.replacementInputs, "")
		}
	}
	if hasOld {
		state.oldText = oldText
	}
	if hasNew {
		state.newText = newText
	}
	p.replacementInputs[target] = state
	return state.oldText, state.newText
}

// ClearReplacementInput discards retained split replacement fields for a target.
func (p *ModifyFilePayload) ClearReplacementInput(target string) {
	if p == nil || p.replacementInputs == nil {
		return
	}
	delete(p.replacementInputs, target)
}
