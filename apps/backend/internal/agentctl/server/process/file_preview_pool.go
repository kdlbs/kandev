package process

import (
	"context"
	"io"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/agentctl/types"
)

type filePreviewEntry struct {
	file    *filePreview
	expires time.Time
	timer   *time.Timer
	cancel  context.CancelFunc
}

type filePreviewPool struct {
	mu        sync.Mutex
	entries   map[string]*filePreviewEntry
	closed    bool
	preparing int
}

func newFilePreviewPool() *filePreviewPool {
	return &filePreviewPool{entries: make(map[string]*filePreviewEntry)}
}

func (p *filePreviewPool) add(file *filePreview) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed || len(p.entries) >= 4 {
		return "", errFilePreviewUnavailable
	}
	token := uuid.NewString()
	entry := &filePreviewEntry{file: file}
	p.entries[token] = entry
	p.renew(token, entry)
	return token, nil
}

// renew runs under the store lock. A stopped callback cannot expire a newer lease.
func (p *filePreviewPool) renew(token string, entry *filePreviewEntry) {
	entry.expires = time.Now().Add(5 * time.Minute)
	deadline := entry.expires
	entry.timer = time.AfterFunc(5*time.Minute, func() { p.removeExpired(token, deadline) })
}

func (p *filePreviewPool) remove(token string) { p.removeExpired(token, time.Time{}) }

func (p *filePreviewPool) removeExpired(token string, deadline time.Time) {
	p.mu.Lock()
	entry := p.entries[token]
	if !deadline.IsZero() && (entry == nil || entry.cancel != nil || entry.expires != deadline) {
		p.mu.Unlock()
		return
	}
	delete(p.entries, token)
	if entry != nil {
		entry.timer.Stop()
	}
	p.mu.Unlock()
	if entry != nil {
		if entry.cancel != nil {
			entry.cancel()
		}
		_ = entry.file.Close()
	}
}

func (p *filePreviewPool) copyTo(ctx context.Context, token string, w io.Writer) error {
	return p.transfer(ctx, token, w, nil)
}

func (p *filePreviewPool) transfer(ctx context.Context, token string, w io.Writer, section *types.FilePreviewRange) error {
	p.mu.Lock()
	entry := p.entries[token]
	if p.closed || entry == nil || entry.cancel != nil || (section != nil) != (entry.file.mode == types.PreviewRangeMode) || (section != nil && !section.Valid(entry.file.Size)) || !time.Now().Before(entry.expires) {
		p.mu.Unlock()
		return errFilePreviewUnavailable
	}
	entry.timer.Stop()
	readCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	entry.cancel = cancel
	p.mu.Unlock()
	defer cancel()
	err := entry.file.copySection(readCtx, w, section)
	p.mu.Lock()
	if err == nil {
		err = readCtx.Err()
	}
	if p.entries[token] != entry {
		err = errFilePreviewUnavailable
	}
	if err == nil && section != nil {
		entry.cancel = nil
		p.renew(token, entry)
	}
	p.mu.Unlock()
	if err != nil || section == nil {
		p.remove(token)
	}
	return err
}

func (p *filePreviewPool) close() {
	p.mu.Lock()
	p.closed = true
	tokens := make([]string, 0, len(p.entries))
	for token := range p.entries {
		tokens = append(tokens, token)
	}
	p.mu.Unlock()
	for _, token := range tokens {
		p.remove(token)
	}
}

func (p *filePreviewPool) reserve() (func(), error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed || len(p.entries)+p.preparing >= 4 {
		return nil, errFilePreviewUnavailable
	}
	p.preparing++
	return func() { p.mu.Lock(); p.preparing--; p.mu.Unlock() }, nil
}
