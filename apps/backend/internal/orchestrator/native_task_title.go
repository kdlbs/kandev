package orchestrator

import (
	"context"
	"html"
	"strings"
	"time"
	"unicode"

	"go.uber.org/zap"
	"golang.org/x/text/unicode/norm"

	"github.com/kandev/kandev/internal/sysprompt"
	"github.com/kandev/kandev/internal/task/models"
)

const (
	nativeTitleBranchTimeout   = time.Minute
	providerTitleRenameTimeout = 2 * time.Second
	systemTagName              = "kandev-system>"
)

// pendingTaskTitleSetter resolves a pending provisional title exactly once.
type pendingTaskTitleSetter interface {
	SetPendingAgentTitle(ctx context.Context, taskID, sessionID, title string) (*models.Task, bool, string, error)
}

// SetPendingTaskTitleSetter wires the write shared with the task title tool. Nil
// leaves that tool as the only automatic title source.
func (s *Service) SetPendingTaskTitleSetter(setter pendingTaskTitleSetter) {
	s.pendingTaskTitles = setter
}

// adoptNativeTaskTitle names a task after its owner session's provider title.
// The first accepted title wins, so the tool and a manual rename keep working. A
// rejected title leaves the handoff pending for the tool.
func (s *Service) adoptNativeTaskTitle(ctx context.Context, taskID, sessionID, title string, candidate bool) {
	if !candidate || s.pendingTaskTitles == nil {
		return
	}
	log := s.logger.WithFields(zap.String("task_id", taskID), zap.String("session_id", sessionID))
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil {
		log.Warn("failed to load task for its native title", zap.Error(err))
		return
	}
	if !models.IsAgentTitleOwner(task.Metadata, sessionID) {
		return
	}
	messages, err := s.repo.ListMessages(ctx, sessionID)
	if err != nil {
		log.Warn("failed to load prompts for the native title check", zap.Error(err))
		return
	}
	prompts := []string{task.Description}
	for _, message := range messages {
		if message.AuthorType == models.MessageAuthorUser {
			prompts = append(prompts, message.Content)
		}
	}
	if !usableNativeTitle(title, prompts) {
		log.Debug("ignored a native title copied from the prompt")
		return
	}
	named, accepted, _, err := s.pendingTaskTitles.SetPendingAgentTitle(
		ctx, taskID, sessionID, title,
	)
	if err != nil {
		log.Warn("failed to adopt native task title", zap.Error(err))
		return
	}
	if !accepted {
		return
	}
	// The rename calls back into agentctl, whose replies arrive on the stream
	// that delivered this event.
	s.titleBranchWorkers.launch(ctx, func(renameCtx context.Context) {
		if _, err := s.RenameGeneratedBranchesForTaskTitle(renameCtx, taskID, sessionID, named.Title); err != nil {
			log.Warn("failed to rename generated task branches", zap.Error(err))
		}
	})
}

// usableNativeTitle rejects titles that repeat injected context or the start of
// a prompt instead of summarizing it.
func usableNativeTitle(title string, prompts []string) bool {
	normalized := normalizeTitleText(title)
	if normalized == "" || strings.Contains(strings.ToLower(html.UnescapeString(title)), systemTagName) {
		return false
	}
	sources := append([]string{sysprompt.KandevContext(), sysprompt.OfficeContext()}, prompts...)
	for _, source := range sources {
		if strings.HasPrefix(normalizeTitleText(source), normalized) ||
			strings.HasPrefix(normalizeTitleText(sysprompt.StripSystemContent(source)), normalized) {
			return false
		}
	}
	return true
}

// normalizeTitleText keeps lowercase letters and digits of the composed form,
// so quoting, escaping, spacing, truncation marks and decomposed accents do not
// hide a copy.
func normalizeTitleText(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, norm.NFC.String(text))
}

// forwardSessionTitle mirrors a local tab name to the running agent. The local
// name is already saved, so a slow or failing agent only delays the caller
// briefly.
func (s *Service) forwardSessionTitle(ctx context.Context, sessionID, name string) {
	setter, ok := s.agentManager.(interface {
		SetSessionTitleBySessionID(context.Context, string, string) (string, error)
	})
	if name == "" || !ok {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, providerTitleRenameTimeout)
	defer cancel()
	if _, err := setter.SetSessionTitleBySessionID(ctx, sessionID, name); err != nil {
		s.logger.Debug("local session rename did not forward to provider",
			zap.String("session_id", sessionID), zap.Error(err))
	}
}
