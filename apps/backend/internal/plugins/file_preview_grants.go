package plugins

import (
	"context"
	"io"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/agentctl/types"
)

type filePreviewSource struct {
	Size      int64
	Validate  func(context.Context) error
	ReadRange func(context.Context, types.FilePreviewRange, io.Writer) error
	Read      func(context.Context, io.Writer) error
	Close     func()
}

type filePreviewGrant struct {
	scope    filePreviewScope
	revision uint64
	ask      bool
	source   *filePreviewSource
	timer    *time.Timer
	expires  time.Time
	cancel   context.CancelFunc
}

type filePreviewGrants struct {
	mu          sync.Mutex
	entries     map[string]*filePreviewGrant
	closed      bool
	active      map[string]int
	activeTotal int
	preparing   map[string]int
}

func newFilePreviewGrants() *filePreviewGrants {
	return &filePreviewGrants{entries: make(map[string]*filePreviewGrant), active: make(map[string]int), preparing: make(map[string]int)}
}

func (g *filePreviewGrants) add(scope filePreviewScope, revision uint64, ask bool, source *filePreviewSource) (string, error) {
	if _, err := scope.key(); err != nil {
		return "", err
	}
	if source == nil || (source.Read == nil) == (source.ReadRange == nil) || source.Close == nil {
		return "", errFilePreviewPolicy
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	count := 0
	for _, entry := range g.entries {
		if entry.scope.UserID == scope.UserID {
			count++
		}
	}
	if g.closed || count >= 4 || len(g.entries) >= 64 {
		return "", errFilePreviewPolicy
	}
	token := uuid.NewString()
	entry := &filePreviewGrant{scope: scope, revision: revision, ask: ask, source: source}
	g.entries[token] = entry
	g.renew(token, entry)
	return token, nil
}

func (g *filePreviewGrants) read(ctx context.Context, token string, scope filePreviewScope, revision uint64, approved bool, w io.Writer) error {
	return g.transfer(ctx, token, scope, revision, approved, w, nil)
}

func (e *filePreviewGrant) matches(scope filePreviewScope, revision uint64) bool {
	return e != nil && e.scope == scope && e.revision == revision && e.cancel == nil && time.Now().Before(e.expires)
}

func (g *filePreviewGrants) approve(ctx context.Context, token string, scope filePreviewScope, revision uint64) error {
	g.mu.Lock()
	e := g.entries[token]
	if g.closed || !e.matches(scope, revision) || !e.ask || e.source.ReadRange == nil {
		g.mu.Unlock()
		return errFilePreviewPolicy
	}
	g.mu.Unlock()
	if err := e.source.Validate(ctx); err != nil {
		g.remove(token)
		return err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.closed || g.entries[token] != e || !e.matches(scope, revision) || !e.ask {
		return errFilePreviewPolicy
	}
	e.ask = false
	return nil
}

func (e *filePreviewGrant) permits(approved bool, section *types.FilePreviewRange) bool {
	if section == nil {
		return e.source.Read != nil && (!e.ask || approved)
	}
	return !e.ask && e.source.ReadRange != nil && section.Valid(e.source.Size)
}

func (g *filePreviewGrants) transfer(ctx context.Context, token string, scope filePreviewScope, revision uint64, approved bool, w io.Writer, section *types.FilePreviewRange) error {
	g.mu.Lock()
	e := g.entries[token]
	if g.closed || !e.matches(scope, revision) || !e.permits(approved, section) || g.active[scope.UserID] >= 1 || g.activeTotal >= 4 {
		g.mu.Unlock()
		return errFilePreviewPolicy
	}
	g.active[scope.UserID]++
	g.activeTotal++
	e.timer.Stop()
	readCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	e.cancel = cancel
	g.mu.Unlock()
	var err error
	if section != nil {
		err = e.source.ReadRange(readCtx, *section, w)
	} else {
		err = e.source.Read(readCtx, w)
	}
	g.mu.Lock()
	g.activeTotal--
	g.active[scope.UserID]--
	if g.active[scope.UserID] == 0 {
		delete(g.active, scope.UserID)
	}
	if err == nil {
		err = readCtx.Err()
	}
	if g.entries[token] != e {
		err = errFilePreviewPolicy
	}
	if err == nil && section != nil {
		e.cancel = nil
		g.renew(token, e)
	}
	g.mu.Unlock()
	if err != nil || section == nil {
		g.remove(token)
	}
	return err
}

// renew runs under the store lock. A stopped callback cannot expire a newer lease.
func (g *filePreviewGrants) renew(token string, entry *filePreviewGrant) {
	entry.expires = time.Now().Add(5 * time.Minute)
	deadline := entry.expires
	entry.timer = time.AfterFunc(5*time.Minute, func() { g.removeExpired(token, deadline) })
}

func (g *filePreviewGrants) remove(token string) { g.removeExpired(token, time.Time{}) }

func (g *filePreviewGrants) removeExpired(token string, deadline time.Time) {
	g.mu.Lock()
	entry := g.entries[token]
	if !deadline.IsZero() && (entry == nil || entry.cancel != nil || entry.expires != deadline) {
		g.mu.Unlock()
		return
	}
	delete(g.entries, token)
	if entry != nil {
		entry.timer.Stop()
	}
	g.mu.Unlock()
	if entry != nil {
		if entry.cancel != nil {
			entry.cancel()
		}
		entry.source.Close()
	}
}

func (g *filePreviewGrants) close() {
	g.mu.Lock()
	g.closed = true
	tokens := make([]string, 0, len(g.entries))
	for token := range g.entries {
		tokens = append(tokens, token)
	}
	g.mu.Unlock()
	for _, token := range tokens {
		g.remove(token)
	}
}

func (g *filePreviewGrants) cancelOwned(token string, scope filePreviewScope) {
	g.mu.Lock()
	entry := g.entries[token]
	owned := entry != nil && entry.scope == scope
	g.mu.Unlock()
	if owned {
		g.remove(token)
	}
}

func (g *filePreviewGrants) revokeScope(scope filePreviewScope) {
	g.mu.Lock()
	var tokens []string
	for token, entry := range g.entries {
		if entry.scope.UserID == scope.UserID && entry.scope.WorkspaceID == scope.WorkspaceID && entry.scope.InstallationID == scope.InstallationID {
			tokens = append(tokens, token)
		}
	}
	g.mu.Unlock()
	for _, token := range tokens {
		g.remove(token)
	}
}

func (g *filePreviewGrants) revokeInstallation(installation string) {
	g.mu.Lock()
	var tokens []string
	for token, entry := range g.entries {
		if entry.scope.InstallationID == installation {
			tokens = append(tokens, token)
		}
	}
	g.mu.Unlock()
	for _, token := range tokens {
		g.remove(token)
	}
}

func (g *filePreviewGrants) reserve(user string) (func(), error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	count := g.preparing[user]
	total := len(g.entries)
	for _, pending := range g.preparing {
		total += pending
	}
	for _, entry := range g.entries {
		if entry.scope.UserID == user {
			count++
		}
	}
	if g.closed || count >= 4 || total >= 64 {
		return nil, errFilePreviewPolicy
	}
	g.preparing[user]++
	return func() {
		g.mu.Lock()
		defer g.mu.Unlock()
		g.preparing[user]--
		if g.preparing[user] == 0 {
			delete(g.preparing, user)
		}
	}, nil
}
