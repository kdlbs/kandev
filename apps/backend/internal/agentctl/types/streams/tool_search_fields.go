package streams

import "strings"

// SetSearchTool records the provider programmatic search tool identity.
func (p *CodeSearchPayload) SetSearchTool(name string) {
	if p != nil {
		p.searchTool = strings.ToLower(strings.TrimSpace(name))
	}
}

// SearchTool returns the transient provider search tool identity.
func (p *CodeSearchPayload) SearchTool() string {
	if p == nil {
		return ""
	}
	return p.searchTool
}

// SetStructuredQuery sets a query backed by structured input. Structured values
// supersede earlier provider title hints.
func (p *CodeSearchPayload) SetStructuredQuery(query string) {
	if p == nil || query == "" {
		return
	}
	if p.Query == "" || p.queryFromHint {
		p.Query = query
		p.queryFromHint = false
	}
}

// SetStructuredPath sets a directory backed by structured input.
func (p *CodeSearchPayload) SetStructuredPath(path string) {
	if p == nil || path == "" {
		return
	}
	if p.Path == "" || p.pathFromHint {
		p.Path = path
		p.pathFromHint = false
	}
}

// SetStructuredGlob sets a file filter or discovery glob from structured input.
func (p *CodeSearchPayload) SetStructuredGlob(glob string) {
	if p == nil || glob == "" {
		return
	}
	if p.Glob == "" || p.globFromHint {
		p.Glob = glob
		p.globFromHint = false
	}
}

// SetStructuredPattern preserves the legacy Pattern field for compatibility.
func (p *CodeSearchPayload) SetStructuredPattern(pattern string) {
	if p == nil || pattern == "" {
		return
	}
	p.Pattern = pattern
}

// SetQueryHint fills a missing query from a provider title hint.
func (p *CodeSearchPayload) SetQueryHint(query string) {
	if p == nil || query == "" || (p.Query != "" && !p.queryFromHint) {
		return
	}
	p.Query = query
	p.queryFromHint = true
}

// SetPathHint fills a missing directory from a provider title hint.
func (p *CodeSearchPayload) SetPathHint(path string) {
	if p == nil || path == "" || (p.Path != "" && !p.pathFromHint) {
		return
	}
	p.Path = path
	p.pathFromHint = true
}

// SetGlobHint fills a missing glob from a provider title hint.
func (p *CodeSearchPayload) SetGlobHint(glob string) {
	if p == nil || glob == "" || (p.Glob != "" && !p.globFromHint) {
		return
	}
	p.Glob = glob
	p.globFromHint = true
}

// QueryIsHint reports whether the current query came from a title hint.
func (p *CodeSearchPayload) QueryIsHint() bool { return p != nil && p.queryFromHint }

// PathIsHint reports whether the current directory came from a title hint.
func (p *CodeSearchPayload) PathIsHint() bool { return p != nil && p.pathFromHint }
