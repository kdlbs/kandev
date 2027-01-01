package github

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/auth/authn"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	userstore "github.com/kandev/kandev/internal/user/store"
)

var errInboxTaskReaderUnavailable = errors.New("PR inbox task reader unavailable")

const inboxAttentionTaskIDChunkSize = 400

func InboxAttentionUserID(ctx context.Context) string {
	identity, ok := authn.IdentityFromContext(ctx)
	if !ok || identity.Synthetic || identity.UserID == "" {
		return userstore.DefaultUserID
	}
	return identity.UserID
}

func (s *Service) ResolveInboxAttentionItem(ctx context.Context, workspace, taskID string) (string, bool, error) {
	scope, err := s.activeInboxAttentionScope(ctx, workspace)
	if err != nil || scope == nil {
		return "", false, err
	}
	parts, err := s.actionableInboxParts(ctx, workspace, scope, []string{taskID})
	if err != nil {
		return "", false, err
	}
	revision, available := inboxTaskRevisions(parts)[taskID]
	return revision, available, nil
}

// ListVisibleInboxAttentionTaskIDs reports which of the given tasks have a pull
// request row in the user's Needs you list, regardless of its pages.
func (s *Service) ListVisibleInboxAttentionTaskIDs(
	ctx context.Context, workspace, userID string, taskIDs []string,
) (map[string]struct{}, error) {
	scope, err := s.activeInboxAttentionScope(ctx, workspace)
	if err != nil || scope == nil {
		return nil, err
	}
	parts, err := s.actionableInboxParts(ctx, workspace, scope, taskIDs)
	if err != nil {
		return nil, err
	}
	hidden, _, err := s.currentHiddenInboxTasks(ctx, workspace, userID, scope.fingerprint, scope.settings)
	if err != nil {
		return nil, err
	}
	visible := make(map[string]struct{}, len(parts))
	for taskID := range parts {
		if _, ok := hidden[taskID]; !ok {
			visible[taskID] = struct{}{}
		}
	}
	return visible, nil
}

type inboxAttentionScope struct {
	fingerprint string
	settings    *WorkspaceSettings
}

// activeInboxAttentionScope returns nil without an active connection, when the
// Inbox shows no pull request rows.
func (s *Service) activeInboxAttentionScope(ctx context.Context, workspace string) (*inboxAttentionScope, error) {
	if err := s.authorizeWorkspaceAccess(ctx, workspace); err != nil {
		return nil, err
	}
	connection, err := s.store.GetWorkspaceConnection(ctx, workspace)
	if err != nil || connection == nil || connection.Status != ConnectionStatusActive {
		return nil, err
	}
	fingerprint, err := s.WorkspaceConnectionFingerprint(ctx, workspace)
	if err != nil {
		return nil, err
	}
	settings, err := s.store.GetWorkspaceSettings(ctx, workspace)
	if err != nil {
		return nil, err
	}
	settingsCopy := *settings
	settingsCopy.GitHubHost = connection.GitHubHost
	return &inboxAttentionScope{fingerprint: fingerprint, settings: &settingsCopy}, nil
}

// actionableInboxParts reads every open pull request of the given tasks and
// keeps the tasks that currently need attention.
func (s *Service) actionableInboxParts(
	ctx context.Context, workspace string, scope *inboxAttentionScope, taskIDs []string,
) (map[string][]inboxPRRevisionPart, error) {
	rows, err := s.listInboxCandidatesForTaskIDs(ctx, workspace, inboxAttentionCursor{}, 0, taskIDs)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	if s.inboxTaskReader == nil {
		return nil, errInboxTaskReaderUnavailable
	}
	tasks, options, err := s.loadInboxPRState(ctx, rows)
	if err != nil {
		return nil, err
	}
	return inboxRevisionParts(rows, tasks, options, workspace, scope.fingerprint, scope.settings, s.now()), nil
}

type inboxPRRevisionPart struct {
	Host    string   `json:"host"`
	Owner   string   `json:"owner"`
	Repo    string   `json:"repo"`
	Number  int      `json:"number"`
	HeadSHA string   `json:"head_sha"`
	Reasons []string `json:"reasons"`
}

func (s *Service) currentHiddenInboxTasks(
	ctx context.Context,
	workspace, userID, fingerprint string,
	settings *WorkspaceSettings,
) (map[string]InboxAttentionHidden, []string, error) {
	hidden := make(map[string]InboxAttentionHidden)
	if userID == "" || s.inboxItemSidecarReader == nil {
		return hidden, nil, nil
	}
	sidecars, err := s.inboxItemSidecarReader.ListInboxItemSidecars(ctx, userID, workspace, s.now())
	if err != nil {
		return nil, nil, err
	}
	byTask, ids := hiddenInboxPRSidecars(sidecars)
	if len(ids) == 0 {
		return hidden, nil, nil
	}
	parts, err := s.actionableInboxParts(ctx, workspace, &inboxAttentionScope{fingerprint: fingerprint, settings: settings}, ids)
	if err != nil {
		return nil, nil, err
	}
	revisions := inboxTaskRevisions(parts)
	for taskID, sidecar := range byTask {
		revision := revisions[taskID]
		if revision == "" || revision != sidecar.Revision {
			continue
		}
		hidden[taskID] = InboxAttentionHidden{State: sidecar.State, SnoozeUntil: sidecar.SnoozeUntil}
	}
	return hidden, sortedInboxHiddenTaskIDs(hidden), nil
}

func hiddenInboxPRSidecars(sidecars []taskmodels.InboxItemSidecar) (map[string]taskmodels.InboxItemSidecar, []string) {
	byTask := make(map[string]taskmodels.InboxItemSidecar)
	ids := make([]string, 0)
	for _, sidecar := range sidecars {
		if sidecar.Kind != taskmodels.InboxItemKindPullRequest {
			continue
		}
		byTask[sidecar.Key] = sidecar
		ids = append(ids, sidecar.Key)
	}
	return byTask, ids
}

func (s *Service) loadInboxPRState(
	ctx context.Context,
	rows []*TaskPR,
) (map[string]taskmodels.PRInboxTaskState, map[string][]*TaskPRAutomationOptions, error) {
	tasks := make(map[string]taskmodels.PRInboxTaskState)
	options := make(map[string][]*TaskPRAutomationOptions)
	for _, taskIDs := range chunkGitHubIDs(inboxTaskIDs(rows), inboxAttentionTaskIDChunkSize) {
		chunkTasks, err := s.inboxTaskReader.LoadPRInboxTaskState(ctx, taskIDs)
		if err != nil {
			return nil, nil, err
		}
		for taskID, task := range chunkTasks {
			tasks[taskID] = task
		}
		chunkOptions, err := s.store.ListTaskPRAutomationOptionsByTaskIDs(ctx, taskIDs)
		if err != nil {
			return nil, nil, err
		}
		for taskID, taskOptions := range chunkOptions {
			options[taskID] = taskOptions
		}
	}
	return tasks, options, nil
}

func (s *Service) listInboxCandidatesForTaskIDs(
	ctx context.Context,
	workspace string,
	cursor inboxAttentionCursor,
	limit int,
	taskIDs []string,
) ([]*TaskPR, error) {
	if len(taskIDs) == 0 {
		return []*TaskPR{}, nil
	}
	taskIDs = uniqueGitHubStrings(taskIDs)
	rows := make([]*TaskPR, 0)
	for _, chunk := range chunkGitHubIDs(taskIDs, inboxAttentionTaskIDChunkSize) {
		chunkRows, err := s.store.listInboxCandidatesFiltered(ctx, workspace, cursor, limit, chunk, nil)
		if err != nil {
			return nil, err
		}
		rows = append(rows, chunkRows...)
	}
	sort.Slice(rows, func(i, j int) bool { return inboxCandidateLess(rows[i], rows[j]) })
	if limit > 0 && len(rows) > limit {
		rows = rows[:limit]
	}
	return rows, nil
}

func (s *Service) listInboxCandidatesExcludingTaskIDs(
	ctx context.Context,
	workspace string,
	cursor inboxAttentionCursor,
	limit int,
	taskIDs []string,
) ([]*TaskPR, error) {
	if len(taskIDs) <= inboxAttentionTaskIDChunkSize {
		return s.store.listInboxCandidatesFiltered(ctx, workspace, cursor, limit, nil, taskIDs)
	}
	excluded := make(map[string]struct{}, len(taskIDs))
	for _, taskID := range taskIDs {
		excluded[taskID] = struct{}{}
	}
	rows := make([]*TaskPR, 0, limit)
	const scanPageSize = inboxAttentionTaskIDChunkSize
	for {
		page, err := s.store.listInboxCandidates(ctx, workspace, cursor, scanPageSize)
		if err != nil {
			return nil, err
		}
		if len(page) == 0 {
			break
		}
		for _, row := range page {
			if _, skip := excluded[row.TaskID]; skip {
				continue
			}
			rows = append(rows, row)
			if limit > 0 && len(rows) == limit {
				return rows, nil
			}
		}
		last := page[len(page)-1]
		cursor = inboxAttentionCursor{TaskID: last.TaskID, Host: last.GitHubHost, Owner: last.Owner,
			Repo: last.Repo, Number: last.PRNumber, ID: last.ID}
		if len(page) < scanPageSize {
			break
		}
	}
	return rows, nil
}

func inboxCandidateLess(left, right *TaskPR) bool {
	if left.TaskID != right.TaskID {
		return left.TaskID < right.TaskID
	}
	if left.GitHubHost != right.GitHubHost {
		return left.GitHubHost < right.GitHubHost
	}
	if left.Owner != right.Owner {
		return left.Owner < right.Owner
	}
	if left.Repo != right.Repo {
		return left.Repo < right.Repo
	}
	if left.PRNumber != right.PRNumber {
		return left.PRNumber < right.PRNumber
	}
	return left.ID < right.ID
}

func chunkGitHubIDs(ids []string, size int) [][]string {
	chunks := make([][]string, 0, (len(ids)+size-1)/size)
	for start := 0; start < len(ids); start += size {
		end := min(start+size, len(ids))
		chunks = append(chunks, ids[start:end])
	}
	return chunks
}

func uniqueGitHubStrings(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	unique := make([]string, 0, len(values))
	for _, value := range values {
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		unique = append(unique, value)
	}
	return unique
}

func inboxRevisionParts(
	rows []*TaskPR,
	tasks map[string]taskmodels.PRInboxTaskState,
	options map[string][]*TaskPRAutomationOptions,
	workspace, fingerprint string,
	settings *WorkspaceSettings,
	now time.Time,
) map[string][]inboxPRRevisionPart {
	parts := make(map[string][]inboxPRRevisionPart)
	for _, pr := range rows {
		task, found := tasks[pr.TaskID]
		if !found || !inboxTaskEligible(task, pr, workspace, settings) {
			continue
		}
		classified := classifyInboxPR(pr, inboxAutoMergeOption(options[pr.TaskID], pr), fingerprint, now)
		if len(classified.reasons) == 0 {
			continue
		}
		reasons := make([]string, 0, len(classified.reasons))
		for _, reason := range classified.reasons {
			reasons = append(reasons, reason.Kind)
		}
		sort.Strings(reasons)
		parts[pr.TaskID] = append(parts[pr.TaskID], inboxPRRevisionPart{
			Host: pr.GitHubHost, Owner: pr.Owner, Repo: pr.Repo,
			Number: pr.PRNumber, HeadSHA: pr.HeadSHA, Reasons: reasons,
		})
	}
	return parts
}

// inboxTaskRevisions omits tasks whose pull requests exceed the revision limit.
func inboxTaskRevisions(parts map[string][]inboxPRRevisionPart) map[string]string {
	revisions := make(map[string]string, len(parts))
	for taskID, taskParts := range parts {
		if len(taskParts) > inboxAttentionMaxLimit {
			continue
		}
		revisions[taskID] = inboxAttentionRevision(taskParts)
	}
	return revisions
}

func inboxAttentionRevision(parts []inboxPRRevisionPart) string {
	ordered := append([]inboxPRRevisionPart(nil), parts...)
	for i := range ordered {
		ordered[i].Reasons = append([]string(nil), ordered[i].Reasons...)
		sort.Strings(ordered[i].Reasons)
	}
	sort.Slice(ordered, func(i, j int) bool {
		if ordered[i].Host != ordered[j].Host {
			return ordered[i].Host < ordered[j].Host
		}
		if ordered[i].Owner != ordered[j].Owner {
			return ordered[i].Owner < ordered[j].Owner
		}
		if ordered[i].Repo != ordered[j].Repo {
			return ordered[i].Repo < ordered[j].Repo
		}
		if ordered[i].Number != ordered[j].Number {
			return ordered[i].Number < ordered[j].Number
		}
		if ordered[i].HeadSHA != ordered[j].HeadSHA {
			return ordered[i].HeadSHA < ordered[j].HeadSHA
		}
		return strings.Join(ordered[i].Reasons, "\x00") < strings.Join(ordered[j].Reasons, "\x00")
	})
	encoded, _ := json.Marshal(ordered)
	digest := sha256.Sum256(encoded)
	return hex.EncodeToString(digest[:])
}

func sortedInboxHiddenTaskIDs(hidden map[string]InboxAttentionHidden) []string {
	ids := make([]string, 0, len(hidden))
	for id := range hidden {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

func inboxAttentionNextWakeAt(hidden map[string]InboxAttentionHidden) *time.Time {
	var next *time.Time
	for _, state := range hidden {
		if state.State != taskmodels.InboxItemSidecarSnoozed || state.SnoozeUntil == nil {
			continue
		}
		if next == nil || state.SnoozeUntil.Before(*next) {
			copy := *state.SnoozeUntil
			next = &copy
		}
	}
	return next
}
