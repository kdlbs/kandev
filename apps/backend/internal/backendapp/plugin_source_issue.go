package backendapp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/jira"
	"github.com/kdlbs/kandev/apps/backend/internal/linear"
	"github.com/kdlbs/kandev/apps/backend/internal/plugins"
	"github.com/kdlbs/kandev/apps/backend/internal/plugins/state"
	taskmodels "github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
	"github.com/kdlbs/kandev/pluginsdk"
)

type pluginSourceIssueController struct {
	tasks    pluginTaskReader
	jira     pluginJiraSourceService
	linear   pluginLinearSourceService
	links    pluginSourceIssueLinkReader
	provider pluginSourceIssueProvider
}

// pluginSourceIssueLinkReader reads the Host-owned plugin link for a task.
type pluginSourceIssueLinkReader interface {
	SourceIssueLink(ctx context.Context, workspaceID, taskID string) (plugins.SourceIssueLink, error)
}

// pluginSourceIssueProvider dispatches the optional typed provider contract.
type pluginSourceIssueProvider interface {
	GetSourceIssueProviderCapabilities(ctx context.Context, binding plugins.SourceIssueProviderBinding) (*plugins.SourceIssueProviderCapabilities, error)
	ApplySourceIssueProviderWriteback(ctx context.Context, binding plugins.SourceIssueProviderBinding, input plugins.SourceIssueProviderWriteback, beforeSend func() error) (string, error)
}

type pluginTaskReader interface {
	GetTask(context.Context, string) (*taskmodels.Task, error)
}

type pluginJiraSourceService interface {
	GetTaskIssueLink(context.Context, string) (*jira.TaskIssueLink, error)
	GetTicketForWorkspace(context.Context, string, string) (*jira.JiraTicket, error)
	AddCommentForWorkspace(context.Context, string, string, string) (string, error)
	DoTransitionForWorkspace(context.Context, string, string, string) error
	AddWorklogForWorkspace(context.Context, string, string, int32, time.Time, string) (string, error)
	SupportsWorklogForWorkspace(context.Context, string) (bool, error)
}

type pluginLinearSourceService interface {
	GetTaskIssueLink(context.Context, string) (*linear.TaskIssueLink, error)
	GetIssueForWorkspace(context.Context, string, string) (*linear.LinearIssue, error)
	AddCommentForWorkspace(context.Context, string, string, string) (string, error)
	SetIssueStateForWorkspace(context.Context, string, string, string) error
}

type pluginTaskSourceLink struct {
	provider       string
	identity       string
	url            string
	installationID string
}

const (
	pluginSourceProviderJira        = "jira"
	pluginSourceProviderLinear      = "linear"
	pluginSourceOperationComment    = "comment"
	pluginSourceOperationTransition = "transition"
	pluginSourceOperationWorklog    = "worklog"
)

func (c pluginSourceIssueController) GetCapabilities(ctx context.Context, workspaceID, taskID string) (*pluginsdk.SourceIssueCapabilities, error) {
	task, link, err := c.resolveTaskSourceLink(ctx, workspaceID, taskID)
	if err != nil {
		return nil, err
	}
	return c.observeCapabilities(ctx, task, link)
}

func (c pluginSourceIssueController) observeCapabilities(ctx context.Context, task *taskmodels.Task, link pluginTaskSourceLink) (*pluginsdk.SourceIssueCapabilities, error) {
	base := &pluginsdk.SourceIssueCapabilities{
		WorkspaceID: task.WorkspaceID, TaskID: task.ID,
		TaskResourceVersion: task.UpdatedAt.UTC().Format(time.RFC3339Nano),
		Provider:            link.provider, Identifier: link.identity, URL: link.url, Title: task.Title,
	}
	switch link.provider {
	case pluginSourceProviderJira:
		return c.jiraCapabilities(ctx, base, link)
	case pluginSourceProviderLinear:
		return c.linearCapabilities(ctx, base, link)
	default:
		return c.pluginCapabilities(ctx, base, link)
	}
}

func (c pluginSourceIssueController) pluginCapabilities(ctx context.Context, result *pluginsdk.SourceIssueCapabilities, link pluginTaskSourceLink) (*pluginsdk.SourceIssueCapabilities, error) {
	result.SourceID = link.identity
	result.Operations = []string{pluginSourceOperationComment}
	if c.provider == nil {
		result.ResourceVersion = pluginProviderSourceIssueVersion(result, link, "provider_unavailable")
		return result, &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorUnavailable}
	}
	capabilities, err := c.provider.GetSourceIssueProviderCapabilities(ctx, plugins.SourceIssueProviderBinding{
		WorkspaceID: result.WorkspaceID, TaskID: result.TaskID, Provider: link.provider,
		InstallationID: link.installationID, SourceID: link.identity,
	})
	if err != nil {
		result.ResourceVersion = pluginProviderSourceIssueVersion(result, link, "provider_unavailable")
		return result, err
	}
	if capabilities == nil {
		return nil, &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorUnavailable}
	}
	result.SourceID = capabilities.SourceID
	if capabilities.Identifier != "" {
		result.Identifier = capabilities.Identifier
	}
	if capabilities.URL != "" {
		result.URL = capabilities.URL
	}
	if capabilities.Title != "" {
		result.Title = capabilities.Title
	}
	result.StatusID, result.StatusName = capabilities.StatusID, capabilities.StatusName
	result.Transitions = append([]pluginsdk.SourceIssueTransition(nil), capabilities.Transitions...)
	result.Operations = append([]string(nil), capabilities.Operations...)
	result.Revision = capabilities.Revision
	result.Generation = capabilities.Generation
	result.InstallationID = link.installationID
	// The persisted link URL is authoritative metadata. A provider cannot
	// redirect the displayed or stored link by returning a different URL.
	result.URL = link.url
	result.ResourceVersion = pluginProviderSourceIssueVersion(result, link, capabilities.Generation)
	return result, nil
}

func (c pluginSourceIssueController) jiraCapabilities(ctx context.Context, result *pluginsdk.SourceIssueCapabilities, link pluginTaskSourceLink) (*pluginsdk.SourceIssueCapabilities, error) {
	result.SourceID = link.identity
	if c.jira == nil {
		result.ResourceVersion = pluginSourceIssueVersion(result, "credentials_unavailable")
		return result, &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorMissingCredentials}
	}
	ticket, err := c.jira.GetTicketForWorkspace(ctx, result.WorkspaceID, link.identity)
	if err != nil {
		result.ResourceVersion = pluginSourceIssueVersion(result, "provider_unavailable")
		return result, pluginJiraSourceError(err)
	}
	if ticket == nil || ticket.Key != link.identity {
		return nil, &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorNotFound}
	}
	result.SourceID = ticket.ID
	if result.SourceID == "" {
		result.SourceID = link.identity
	}
	result.Title, result.StatusID, result.StatusName = ticket.Summary, ticket.StatusID, ticket.StatusName
	result.Transitions = jiraSourceTransitions(ticket.Transitions)
	result.Operations = []string{pluginSourceOperationComment, pluginSourceOperationTransition}
	if supported, supportErr := c.jira.SupportsWorklogForWorkspace(ctx, result.WorkspaceID); supportErr == nil && supported {
		result.Operations = append(result.Operations, pluginSourceOperationWorklog)
	}
	result.ResourceVersion = pluginSourceIssueVersion(result, ticket.Updated)
	return result, nil
}

func jiraSourceTransitions(transitions []jira.JiraTransition) []pluginsdk.SourceIssueTransition {
	result := make([]pluginsdk.SourceIssueTransition, 0, len(transitions))
	for _, transition := range transitions {
		if transition.ID == "" {
			continue
		}
		name := transition.ToStatusName
		if name == "" {
			name = transition.Name
		}
		result = append(result, pluginsdk.SourceIssueTransition{TargetID: transition.ID, TargetName: name})
	}
	return result
}

func (c pluginSourceIssueController) linearCapabilities(ctx context.Context, result *pluginsdk.SourceIssueCapabilities, link pluginTaskSourceLink) (*pluginsdk.SourceIssueCapabilities, error) {
	if c.linear == nil {
		result.SourceID = link.identity
		result.ResourceVersion = pluginSourceIssueVersion(result, "credentials_unavailable")
		return result, &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorMissingCredentials}
	}
	issue, err := c.linear.GetIssueForWorkspace(ctx, result.WorkspaceID, link.identity)
	if err != nil {
		result.SourceID = link.identity
		result.ResourceVersion = pluginSourceIssueVersion(result, "provider_unavailable")
		return result, pluginLinearSourceError(err)
	}
	if issue == nil || issue.Identifier != link.identity {
		return nil, &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorNotFound}
	}
	result.SourceID, result.Title = issue.ID, issue.Title
	result.StatusID, result.StatusName = issue.StateID, issue.StateName
	result.Transitions = linearSourceTransitions(issue.States)
	result.Operations = []string{pluginSourceOperationComment, pluginSourceOperationTransition}
	result.ResourceVersion = pluginSourceIssueVersion(result, issue.Updated)
	return result, nil
}

func linearSourceTransitions(states []linear.LinearWorkflowState) []pluginsdk.SourceIssueTransition {
	result := make([]pluginsdk.SourceIssueTransition, 0, len(states))
	for _, state := range states {
		if state.ID != "" {
			result = append(result, pluginsdk.SourceIssueTransition{TargetID: state.ID, TargetName: state.Name})
		}
	}
	return result
}

func (c pluginSourceIssueController) ApplyWriteback(ctx context.Context, input plugins.SourceIssueWritebackInput, beforeSend func() error) (string, error) {
	switch input.Operation {
	case pluginSourceOperationComment, pluginSourceOperationTransition, pluginSourceOperationWorklog:
	default:
		return "", &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorUnsupported}
	}
	if beforeSend == nil {
		return "", &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorUnavailable}
	}
	task, link, err := c.resolveTaskSourceLink(ctx, input.WorkspaceID, input.TaskID)
	if err != nil {
		return "", err
	}
	current, err := c.observeCapabilities(ctx, task, link)
	if err != nil {
		return "", err
	}
	if !sourceIssueVersionMatches(current, input) {
		return "", &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorStale}
	}
	if !sourceIssueOperationAdvertised(current, input.Operation) {
		return "", &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorUnsupported}
	}
	if input.Operation == pluginSourceOperationTransition && !sourceIssueTransitionAllowed(current.Transitions, input.TargetID) {
		return "", &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorUnsupported}
	}
	if input.Operation == pluginSourceOperationWorklog {
		if err := validatePluginSourceIssueWorklog(input); err != nil {
			return "", err
		}
	}
	switch link.provider {
	case pluginSourceProviderJira:
		if err := beforeSend(); err != nil {
			return "", err
		}
		return c.applyJiraWriteback(ctx, current, input)
	case pluginSourceProviderLinear:
		if input.Operation == pluginSourceOperationWorklog {
			return "", &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorUnsupported}
		}
		if err := beforeSend(); err != nil {
			return "", err
		}
		return c.applyLinearWriteback(ctx, current, input)
	default:
		return c.applyPluginWriteback(ctx, current, link, input, beforeSend)
	}
}

func sourceIssueOperationAdvertised(current *pluginsdk.SourceIssueCapabilities, operation string) bool {
	for _, advertised := range current.Operations {
		if advertised == operation {
			return true
		}
	}
	return false
}

func validatePluginSourceIssueWorklog(input plugins.SourceIssueWritebackInput) error {
	if input.DurationSeconds <= 0 || input.DurationSeconds > 30*24*60*60 {
		return &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorUnsupported}
	}
	if _, err := time.Parse(time.RFC3339, input.StartedAt); err != nil {
		return &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorUnsupported}
	}
	if len(input.Comment) > 32768 {
		return &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorUnsupported}
	}
	return nil
}

func (c pluginSourceIssueController) applyPluginWriteback(
	ctx context.Context,
	current *pluginsdk.SourceIssueCapabilities,
	link pluginTaskSourceLink,
	input plugins.SourceIssueWritebackInput,
	beforeSend func() error,
) (string, error) {
	if c.provider == nil {
		return "", &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorUnavailable}
	}
	return c.provider.ApplySourceIssueProviderWriteback(ctx, plugins.SourceIssueProviderBinding{
		WorkspaceID: input.WorkspaceID, TaskID: input.TaskID, Provider: link.provider,
		InstallationID: link.installationID, SourceID: current.SourceID,
	}, plugins.SourceIssueProviderWriteback{
		OperationID: input.OperationID, Operation: input.Operation, ExpectedRevision: current.Revision,
		ExpectedGeneration: current.Generation,
		Body:               input.Body, TargetID: input.TargetID, DurationSeconds: input.DurationSeconds,
		StartedAt: input.StartedAt, Comment: input.Comment,
	}, beforeSend)
}

func sourceIssueVersionMatches(current *pluginsdk.SourceIssueCapabilities, input plugins.SourceIssueWritebackInput) bool {
	return current != nil && current.Provider == input.Provider && current.SourceID == input.SourceID &&
		current.TaskResourceVersion == input.ExpectedTaskResourceVersion &&
		current.ResourceVersion == input.ExpectedSourceResourceVersion
}

func sourceIssueTransitionAllowed(transitions []pluginsdk.SourceIssueTransition, targetID string) bool {
	for _, transition := range transitions {
		if transition.TargetID == targetID {
			return true
		}
	}
	return false
}

func (c pluginSourceIssueController) applyJiraWriteback(ctx context.Context, current *pluginsdk.SourceIssueCapabilities, input plugins.SourceIssueWritebackInput) (string, error) {
	if input.Operation == pluginSourceOperationWorklog {
		started, _ := time.Parse(time.RFC3339, input.StartedAt)
		worklogID, err := c.jira.AddWorklogForWorkspace(ctx, input.WorkspaceID, current.Identifier,
			input.DurationSeconds, started, input.Comment)
		if err != nil {
			return "", pluginJiraWriteError(err)
		}
		return worklogID, nil
	}
	if input.Operation == pluginSourceOperationComment {
		commentID, err := c.jira.AddCommentForWorkspace(ctx, input.WorkspaceID, current.Identifier, input.Body)
		if err != nil {
			return "", pluginJiraWriteError(err)
		}
		return commentID, nil
	}
	err := c.jira.DoTransitionForWorkspace(ctx, input.WorkspaceID, current.Identifier, input.TargetID)
	return "", pluginJiraWriteErrorIfNeeded(err)
}

func pluginJiraWriteErrorIfNeeded(err error) error {
	if err == nil {
		return nil
	}
	return pluginJiraWriteError(err)
}

func (c pluginSourceIssueController) applyLinearWriteback(ctx context.Context, current *pluginsdk.SourceIssueCapabilities, input plugins.SourceIssueWritebackInput) (string, error) {
	if input.Operation == pluginSourceOperationComment {
		commentID, err := c.linear.AddCommentForWorkspace(ctx, input.WorkspaceID, current.SourceID, input.Body)
		if err != nil {
			return "", pluginLinearWriteError(err)
		}
		return commentID, nil
	}
	err := c.linear.SetIssueStateForWorkspace(ctx, input.WorkspaceID, current.SourceID, input.TargetID)
	return "", pluginLinearWriteErrorIfNeeded(err)
}

func pluginLinearWriteErrorIfNeeded(err error) error {
	if err == nil {
		return nil
	}
	return pluginLinearWriteError(err)
}

func (c pluginSourceIssueController) resolveTaskSourceLink(ctx context.Context, workspaceID, taskID string) (*taskmodels.Task, pluginTaskSourceLink, error) {
	if c.tasks == nil {
		return nil, pluginTaskSourceLink{}, &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorUnavailable}
	}
	task, err := c.tasks.GetTask(ctx, taskID)
	if err != nil || task == nil || task.WorkspaceID != workspaceID {
		return nil, pluginTaskSourceLink{}, &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorNotFound, Cause: err}
	}
	links := make([]pluginTaskSourceLink, 0, 3)
	jiraLink, found, linkErr := c.resolveJiraTaskSourceLink(ctx, task, workspaceID, taskID)
	if linkErr != nil {
		return nil, pluginTaskSourceLink{}, linkErr
	}
	if found {
		links = append(links, jiraLink)
	}
	linearLink, found, linkErr := c.resolveLinearTaskSourceLink(ctx, task, workspaceID, taskID)
	if linkErr != nil {
		return nil, pluginTaskSourceLink{}, linkErr
	}
	if found {
		links = append(links, linearLink)
	}
	pluginLink, found, linkErr := c.resolvePluginTaskSourceLink(ctx, workspaceID, taskID)
	if linkErr != nil {
		return nil, pluginTaskSourceLink{}, linkErr
	}
	if found {
		links = append(links, pluginLink)
	}
	if len(links) == 0 {
		return nil, pluginTaskSourceLink{}, &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorNotFound}
	}
	if len(links) != 1 {
		return nil, pluginTaskSourceLink{}, &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorStale, Cause: errors.New("task has multiple linked issue providers")}
	}
	return task, links[0], nil
}

//nolint:dupl // Provider-specific link identity and error types stay explicit at this adapter.
func (c pluginSourceIssueController) resolveJiraTaskSourceLink(ctx context.Context, task *taskmodels.Task, workspaceID, taskID string) (pluginTaskSourceLink, bool, error) {
	if c.jira == nil {
		return pluginTaskSourceLink{}, false, nil
	}
	link, err := c.jira.GetTaskIssueLink(ctx, taskID)
	if err != nil {
		if errors.Is(err, jira.ErrSourceLinkNotFound) {
			return pluginTaskSourceLink{}, false, nil
		}
		if errors.Is(err, jira.ErrSourceLinkAmbiguous) {
			return pluginTaskSourceLink{}, false, &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorStale, Cause: err}
		}
		return pluginTaskSourceLink{}, false, &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorUnavailable, Cause: err}
	}
	if link == nil || link.WorkspaceID != workspaceID || metadataString(task.Metadata, "jira_issue_key") != link.IssueKey ||
		metadataString(task.Metadata, "jira_issue_url") != link.IssueURL {
		return pluginTaskSourceLink{}, false, &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorStale}
	}
	return pluginTaskSourceLink{provider: pluginSourceProviderJira, identity: link.IssueKey, url: link.IssueURL}, true, nil
}

//nolint:dupl // Provider-specific link identity and error types stay explicit at this adapter.
func (c pluginSourceIssueController) resolveLinearTaskSourceLink(ctx context.Context, task *taskmodels.Task, workspaceID, taskID string) (pluginTaskSourceLink, bool, error) {
	if c.linear == nil {
		return pluginTaskSourceLink{}, false, nil
	}
	link, err := c.linear.GetTaskIssueLink(ctx, taskID)
	if err != nil {
		if errors.Is(err, linear.ErrSourceLinkNotFound) {
			return pluginTaskSourceLink{}, false, nil
		}
		if errors.Is(err, linear.ErrSourceLinkAmbiguous) {
			return pluginTaskSourceLink{}, false, &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorStale, Cause: err}
		}
		return pluginTaskSourceLink{}, false, &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorUnavailable, Cause: err}
	}
	if link == nil || link.WorkspaceID != workspaceID || metadataString(task.Metadata, "linear_issue_identifier") != link.IssueIdentifier ||
		metadataString(task.Metadata, "linear_issue_url") != link.IssueURL {
		return pluginTaskSourceLink{}, false, &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorStale}
	}
	return pluginTaskSourceLink{provider: pluginSourceProviderLinear, identity: link.IssueIdentifier, url: link.IssueURL}, true, nil
}

// resolvePluginTaskSourceLink reads the Host-owned plugin link. A link whose
// owner is missing is still returned so dispatch can fail closed against the
// recorded installation instead of falling back to another one.
func (c pluginSourceIssueController) resolvePluginTaskSourceLink(ctx context.Context, workspaceID, taskID string) (pluginTaskSourceLink, bool, error) {
	if c.links == nil {
		return pluginTaskSourceLink{}, false, nil
	}
	link, err := c.links.SourceIssueLink(ctx, workspaceID, taskID)
	if err != nil {
		if errors.Is(err, state.ErrSourceIssueLinkNotFound) {
			return pluginTaskSourceLink{}, false, nil
		}
		return pluginTaskSourceLink{}, false, &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorUnavailable, Cause: err}
	}
	if link.WorkspaceID != workspaceID || link.TaskID != taskID || link.Provider == "" ||
		link.InstallationID == "" || link.SourceID == "" {
		return pluginTaskSourceLink{}, false, &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorStale}
	}
	if link.Provider == pluginSourceProviderJira || link.Provider == pluginSourceProviderLinear {
		return pluginTaskSourceLink{}, false, &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorStale}
	}
	return pluginTaskSourceLink{
		provider: link.Provider, identity: link.SourceID, url: link.SourceURL, installationID: link.InstallationID,
	}, true, nil
}

// ValidateSourceIssueLink verifies the task workspace and current version and
// rejects a second association with a native integration. The command store
// rejects a different plugin association atomically.
func (c pluginSourceIssueController) ValidateSourceIssueLink(ctx context.Context, input plugins.SourceIssueLinkInput) error {
	if c.tasks == nil {
		return &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorUnavailable}
	}
	task, err := c.tasks.GetTask(ctx, input.TaskID)
	if err != nil {
		if errors.Is(err, repoerrors.ErrTaskNotFound) {
			return &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorNotFound, Cause: err}
		}
		return &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorUnavailable, Cause: err}
	}
	if task == nil || task.WorkspaceID != input.WorkspaceID {
		return &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorNotFound}
	}
	if task.UpdatedAt.UTC().Format(time.RFC3339Nano) != input.ExpectedTaskResourceVersion {
		return &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorStale}
	}
	if err := c.nativeSourceIssueLinkConflict(ctx, task, input); err != nil {
		return err
	}
	if c.links == nil {
		return nil
	}
	existing, err := c.links.SourceIssueLink(ctx, input.WorkspaceID, input.TaskID)
	if err != nil {
		if errors.Is(err, state.ErrSourceIssueLinkNotFound) {
			return nil
		}
		return &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorUnavailable, Cause: err}
	}
	if existing.Provider != input.Provider || existing.SourceID != input.SourceID ||
		existing.SourceURL != input.SourceURL || existing.InstallationID == "" {
		return &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorStale, Cause: errors.New("task already has a different source issue link")}
	}
	return nil
}

// ValidateSourceIssueWritebackReservation re-reads the local task and stored
// link immediately before the Host reserves a send. It never performs network
// I/O. A task edit or link replacement after observation fails closed.
func (c pluginSourceIssueController) ValidateSourceIssueWritebackReservation(ctx context.Context, input plugins.SourceIssueWritebackInput) error {
	if c.tasks == nil {
		return &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorUnavailable}
	}
	task, err := c.tasks.GetTask(ctx, input.TaskID)
	if err != nil {
		if errors.Is(err, repoerrors.ErrTaskNotFound) {
			return &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorNotFound, Cause: err}
		}
		return &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorUnavailable, Cause: err}
	}
	if task == nil || task.WorkspaceID != input.WorkspaceID {
		return &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorNotFound}
	}
	if task.UpdatedAt.UTC().Format(time.RFC3339Nano) != input.ExpectedTaskResourceVersion {
		return &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorStale}
	}
	if input.ExpectedInstallationID == "" {
		return c.validateNativeWritebackReservation(ctx, input)
	}
	return c.validatePluginWritebackReservation(ctx, input)
}

func (c pluginSourceIssueController) validateNativeWritebackReservation(ctx context.Context, input plugins.SourceIssueWritebackInput) error {
	task, link, err := c.resolveTaskSourceLink(ctx, input.WorkspaceID, input.TaskID)
	if err != nil {
		return err
	}
	if task == nil || link.provider != input.Provider {
		return &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorStale}
	}
	if input.ExpectedSourceIdentifier != "" && link.identity != input.ExpectedSourceIdentifier {
		return &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorStale}
	}
	return nil
}

func (c pluginSourceIssueController) validatePluginWritebackReservation(ctx context.Context, input plugins.SourceIssueWritebackInput) error {
	if c.links == nil {
		return &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorUnavailable}
	}
	link, err := c.links.SourceIssueLink(ctx, input.WorkspaceID, input.TaskID)
	if err != nil {
		if errors.Is(err, state.ErrSourceIssueLinkNotFound) {
			return &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorNotFound, Cause: err}
		}
		return &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorUnavailable, Cause: err}
	}
	if link.Provider != input.Provider || link.SourceID != input.SourceID ||
		link.InstallationID != input.ExpectedInstallationID {
		return &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorStale, Cause: errors.New("source issue link changed")}
	}
	return nil
}

func (c pluginSourceIssueController) nativeSourceIssueLinkConflict(ctx context.Context, task *taskmodels.Task, input plugins.SourceIssueLinkInput) error {
	if c.jira != nil {
		link, err := c.jira.GetTaskIssueLink(ctx, input.TaskID)
		switch {
		case err == nil && link != nil:
			return &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorStale, Cause: errors.New("task already has a native Jira link")}
		case errors.Is(err, jira.ErrSourceLinkAmbiguous):
			return &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorStale, Cause: err}
		case err != nil && !errors.Is(err, jira.ErrSourceLinkNotFound):
			return &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorUnavailable, Cause: err}
		}
	}
	if c.linear != nil {
		link, err := c.linear.GetTaskIssueLink(ctx, input.TaskID)
		switch {
		case err == nil && link != nil:
			return &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorStale, Cause: errors.New("task already has a native Linear link")}
		case errors.Is(err, linear.ErrSourceLinkAmbiguous):
			return &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorStale, Cause: err}
		case err != nil && !errors.Is(err, linear.ErrSourceLinkNotFound):
			return &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorUnavailable, Cause: err}
		}
	}
	return nil
}

func metadataString(metadata map[string]interface{}, key string) string {
	if metadata == nil {
		return ""
	}
	value, _ := metadata[key].(string)
	return value
}

func pluginSourceIssueVersion(item *pluginsdk.SourceIssueCapabilities, providerVersion string) string {
	transitions := append([]pluginsdk.SourceIssueTransition(nil), item.Transitions...)
	sort.Slice(transitions, func(i, j int) bool {
		if transitions[i].TargetID == transitions[j].TargetID {
			return transitions[i].TargetName < transitions[j].TargetName
		}
		return transitions[i].TargetID < transitions[j].TargetID
	})
	value := struct {
		WorkspaceID string
		TaskID      string
		TaskVersion string
		Provider    string
		SourceID    string
		Identifier  string
		URL         string
		ProviderVer string
		StatusID    string
		Transitions []pluginsdk.SourceIssueTransition
	}{item.WorkspaceID, item.TaskID, item.TaskResourceVersion, item.Provider, item.SourceID,
		item.Identifier, item.URL, providerVersion, item.StatusID, transitions}
	encoded, _ := json.Marshal(value)
	digest := sha256.Sum256(encoded)
	return hex.EncodeToString(digest[:])
}

// pluginProviderSourceIssueVersion binds a plugin observation to the owning
// installation, dispatch generation, tracker revision, and sorted operations.
// Native provider hashes stay on pluginSourceIssueVersion.
func pluginProviderSourceIssueVersion(item *pluginsdk.SourceIssueCapabilities, link pluginTaskSourceLink, generation string) string {
	transitions := append([]pluginsdk.SourceIssueTransition(nil), item.Transitions...)
	sort.Slice(transitions, func(i, j int) bool {
		if transitions[i].TargetID == transitions[j].TargetID {
			return transitions[i].TargetName < transitions[j].TargetName
		}
		return transitions[i].TargetID < transitions[j].TargetID
	})
	operations := append([]string(nil), item.Operations...)
	sort.Strings(operations)
	value := struct {
		WorkspaceID    string
		TaskID         string
		TaskVersion    string
		Provider       string
		InstallationID string
		SourceID       string
		Identifier     string
		URL            string
		Revision       string
		Generation     string
		StatusID       string
		Operations     []string
		Transitions    []pluginsdk.SourceIssueTransition
	}{item.WorkspaceID, item.TaskID, item.TaskResourceVersion, item.Provider, link.installationID,
		item.SourceID, item.Identifier, item.URL, item.Revision, generation, item.StatusID, operations, transitions}
	encoded, _ := json.Marshal(value)
	digest := sha256.Sum256(encoded)
	return hex.EncodeToString(digest[:])
}

func pluginJiraSourceError(err error) error {
	return pluginProviderReadError(err, func(status int) plugins.SourceIssueErrorKind {
		if status == http.StatusUnauthorized || status == http.StatusForbidden {
			return plugins.SourceIssueErrorMissingCredentials
		}
		if status == http.StatusNotFound {
			return plugins.SourceIssueErrorNotFound
		}
		if status == http.StatusTooManyRequests {
			return plugins.SourceIssueErrorRateLimited
		}
		return plugins.SourceIssueErrorUnavailable
	}, func() bool { return errors.Is(err, jira.ErrNotConfigured) })
}

func pluginLinearSourceError(err error) error {
	return pluginProviderReadError(err, func(status int) plugins.SourceIssueErrorKind {
		if status == http.StatusUnauthorized || status == http.StatusForbidden {
			return plugins.SourceIssueErrorMissingCredentials
		}
		if status == http.StatusNotFound {
			return plugins.SourceIssueErrorNotFound
		}
		if status == http.StatusTooManyRequests {
			return plugins.SourceIssueErrorRateLimited
		}
		return plugins.SourceIssueErrorUnavailable
	}, func() bool { return errors.Is(err, linear.ErrNotConfigured) })
}

func pluginJiraWriteError(err error) error {
	if errors.Is(err, jira.ErrWorklogReceiptMissing) {
		return &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorUncertain, Cause: err}
	}
	if errors.Is(err, jira.ErrPluginWritebackUnsupported) {
		return &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorUnsupported, Cause: err}
	}
	return pluginProviderWriteError(err, func(status int) plugins.SourceIssueErrorKind {
		if status == http.StatusTooManyRequests {
			return plugins.SourceIssueErrorRateLimited
		}
		if status == http.StatusNotFound {
			return plugins.SourceIssueErrorNotFound
		}
		if status == http.StatusUnauthorized || status == http.StatusForbidden {
			return plugins.SourceIssueErrorMissingCredentials
		}
		if status >= 400 && status < 500 {
			return plugins.SourceIssueErrorUnsupported
		}
		return plugins.SourceIssueErrorUncertain
	}, func() bool { return errors.Is(err, jira.ErrNotConfigured) })
}

func pluginLinearWriteError(err error) error {
	if errors.Is(err, linear.ErrPluginWritebackUnsupported) {
		return &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorUnsupported, Cause: err}
	}
	return pluginProviderWriteError(err, func(status int) plugins.SourceIssueErrorKind {
		if status == http.StatusTooManyRequests {
			return plugins.SourceIssueErrorRateLimited
		}
		if status == http.StatusNotFound {
			return plugins.SourceIssueErrorNotFound
		}
		if status == http.StatusUnauthorized || status == http.StatusForbidden {
			return plugins.SourceIssueErrorMissingCredentials
		}
		if status >= 400 && status < 500 {
			return plugins.SourceIssueErrorUnsupported
		}
		return plugins.SourceIssueErrorUncertain
	}, func() bool { return errors.Is(err, linear.ErrNotConfigured) })
}

func pluginProviderReadError(err error, classify func(int) plugins.SourceIssueErrorKind, missingCredentials func() bool) error {
	if missingCredentials() {
		return &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorMissingCredentials, Cause: err}
	}
	var jiraErr *jira.APIError
	if errors.As(err, &jiraErr) {
		return &plugins.SourceIssueError{Kind: classify(jiraErr.StatusCode), Cause: err}
	}
	var linearErr *linear.APIError
	if errors.As(err, &linearErr) {
		return &plugins.SourceIssueError{Kind: classify(linearErr.StatusCode), Cause: err}
	}
	return &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorUnavailable, Cause: err}
}

// pluginProviderWriteError classifies a provider write failure. A transport
// error or an unclassified response may have reached the tracker, so it is
// UNCERTAIN rather than a known no-effect failure.
func pluginProviderWriteError(err error, classify func(int) plugins.SourceIssueErrorKind, missingCredentials func() bool) error {
	if missingCredentials() {
		return &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorMissingCredentials, Cause: err}
	}
	var jiraErr *jira.APIError
	if errors.As(err, &jiraErr) {
		return &plugins.SourceIssueError{Kind: classify(jiraErr.StatusCode), Cause: err}
	}
	var linearErr *linear.APIError
	if errors.As(err, &linearErr) {
		return &plugins.SourceIssueError{Kind: classify(linearErr.StatusCode), Cause: err}
	}
	return &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorUncertain, Cause: err}
}

var _ plugins.SourceIssueController = pluginSourceIssueController{}
