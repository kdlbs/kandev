package codexappserver

import (
	"encoding/json"
	"sync"

	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/streams"
	"go.uber.org/zap"
)

const pendingSessionNoticeLimit = 32

// The provider can report a warning before thread/start returns its owner.
// The binding lock also orders queued warnings before later live warnings.
type sessionNoticeBinding struct {
	mu      sync.Mutex
	active  bool
	pending []streams.AgentEvent
}

func (a *Adapter) beginNoticeBinding() {
	if !a.cfg.SessionNotices {
		return
	}
	binding := &a.noticeBinding
	binding.mu.Lock()
	binding.active = true
	binding.pending = nil
	binding.mu.Unlock()
}

func (a *Adapter) finishNoticeBinding(threadID string) {
	if !a.cfg.SessionNotices {
		return
	}
	binding := &a.noticeBinding
	binding.mu.Lock()
	defer binding.mu.Unlock()
	binding.active = false
	pending := binding.pending
	binding.pending = nil
	if threadID == "" || a.GetSessionID() != threadID {
		return
	}
	for _, event := range pending {
		if event.SessionID == threadID {
			a.emit(event)
		}
	}
}

func (a *Adapter) handleSessionWarning(raw json.RawMessage) {
	if !a.cfg.SessionNotices {
		return
	}
	var warning struct {
		ThreadID string `json:"threadId"`
		Message  string `json:"message"`
	}
	if err := json.Unmarshal(raw, &warning); err != nil || warning.ThreadID == "" {
		return
	}
	notice, ok := streams.NormalizeSessionNotice(streams.SessionNotice{
		AgentType: a.cfg.AgentID, Severity: streams.SessionNoticeWarning, Title: warning.Message,
	})
	if !ok {
		return
	}
	event := streams.AgentEvent{Type: streams.EventTypeSessionNotice, SessionID: warning.ThreadID, SessionNotice: &notice}
	binding := &a.noticeBinding
	binding.mu.Lock()
	defer binding.mu.Unlock()
	if binding.active {
		if len(binding.pending) < pendingSessionNoticeLimit {
			binding.pending = append(binding.pending, event)
		} else {
			a.log.Warn("dropping Codex warning: binding buffer full", zap.String("thread_id", warning.ThreadID))
		}
		return
	}
	if a.GetSessionID() == warning.ThreadID {
		a.emit(event)
	}
}
