package jira

import (
	"context"
	"errors"
	"time"
)

var ErrPluginWritebackUnsupported = errors.New("jira: linked issue writeback is unsupported by this client")

// ErrWorklogReceiptMissing reports a 2xx worklog response that did not
// establish the tracker worklog identity. The worklog may have been recorded,
// so callers must treat it as an unconfirmed outcome.
var ErrWorklogReceiptMissing = errors.New("jira: worklog response did not include a worklog id")

type pluginCommentClient interface {
	AddComment(context.Context, string, string) (string, error)
}

type pluginWorklogClient interface {
	AddWorklog(context.Context, string, int32, time.Time, string) (string, error)
}

// GetTicketForWorkspace reads one issue with the credentials owned by workspaceID.
func (s *Service) GetTicketForWorkspace(ctx context.Context, workspaceID, issueKey string) (*JiraTicket, error) {
	client, err := s.clientFor(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	return client.GetTicket(ctx, issueKey)
}

// AddCommentForWorkspace writes one comment through the workspace-owned client.
func (s *Service) AddCommentForWorkspace(ctx context.Context, workspaceID, issueKey, body string) (string, error) {
	client, err := s.clientFor(ctx, workspaceID)
	if err != nil {
		return "", err
	}
	commenter, ok := client.(pluginCommentClient)
	if !ok {
		return "", ErrPluginWritebackUnsupported
	}
	return commenter.AddComment(ctx, issueKey, body)
}

// SupportsWorklogForWorkspace reports whether the workspace-owned client
// implements the worklog endpoint. OAuth uses the MCP client, which does not.
func (s *Service) SupportsWorklogForWorkspace(ctx context.Context, workspaceID string) (bool, error) {
	client, err := s.clientFor(ctx, workspaceID)
	if err != nil {
		return false, err
	}
	_, ok := client.(pluginWorklogClient)
	return ok, nil
}

// AddWorklogForWorkspace records work with the workspace-owned client and
// returns the tracker worklog ID.
func (s *Service) AddWorklogForWorkspace(ctx context.Context, workspaceID, issueKey string, timeSpentSeconds int32, started time.Time, comment string) (string, error) {
	client, err := s.clientFor(ctx, workspaceID)
	if err != nil {
		return "", err
	}
	worklogger, ok := client.(pluginWorklogClient)
	if !ok {
		return "", ErrPluginWritebackUnsupported
	}
	return worklogger.AddWorklog(ctx, issueKey, timeSpentSeconds, started, comment)
}

// DoTransitionForWorkspace applies a previously-observed transition through
// the workspace-owned client.
func (s *Service) DoTransitionForWorkspace(ctx context.Context, workspaceID, issueKey, transitionID string) error {
	client, err := s.clientFor(ctx, workspaceID)
	if err != nil {
		return err
	}
	return client.DoTransition(ctx, issueKey, transitionID)
}
