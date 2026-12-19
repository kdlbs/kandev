package streams

// SetPendingStartLine remembers a split inclusive range start until its end arrives.
func (p *ReadFilePayload) SetPendingStartLine(line int) {
	if p != nil {
		p.pendingStartLine = line
	}
}

// SetPendingEndLine remembers a split inclusive range end until its start arrives.
func (p *ReadFilePayload) SetPendingEndLine(line int) {
	if p != nil {
		p.pendingEndLine = line
	}
}

// PendingStartLine returns the remembered split range start.
func (p *ReadFilePayload) PendingStartLine() int {
	if p == nil {
		return 0
	}
	return p.pendingStartLine
}

// PendingEndLine returns the remembered split range end.
func (p *ReadFilePayload) PendingEndLine() int {
	if p == nil {
		return 0
	}
	return p.pendingEndLine
}
