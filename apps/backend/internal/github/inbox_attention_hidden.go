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

func InboxAttentionUserID(ctx context.Context) string {
	identity, ok := authn.IdentityFromContext(ctx)
	if !ok || identity.Synthetic || identity.UserID == "" {
		return userstore.DefaultUserID
	}
	return identity.UserID
}

func (s *Service) ResolveInboxAttentionItem(ctx context.Context, workspace, taskID string) (string, bool, error) {
	if err := s.authorizeWorkspaceAccess(ctx, workspace); err != nil {
		return "", false, err
	}
	connection, err := s.store.GetWorkspaceConnection(ctx, workspace)
	if err != nil || connection == nil || connection.Status != ConnectionStatusActive {
		return "", false, err
	}
	fingerprint, err := s.WorkspaceConnectionFingerprint(ctx, workspace)
	if err != nil {
		return "", false, err
	}
	settings, err := s.store.GetWorkspaceSettings(ctx, workspace)
	if err != nil {
		return "", false, err
	}
	settingsCopy := *settings
	settingsCopy.GitHubHost = connection.GitHubHost
	rows, err := s.store.listInboxCandidatesFiltered(ctx, workspace, inboxAttentionCursor{}, 0, []string{taskID}, nil)
	if err != nil || len(rows) == 0 {
		return "", false, err
	}
	if s.inboxTaskReader == nil {
		return "", false, errInboxTaskReaderUnavailable
	}
	ids := inboxTaskIDs(rows)
	tasks, err := s.inboxTaskReader.LoadPRInboxTaskState(ctx, ids)
	if err != nil {
		return "", false, err
	}
	options, err := s.store.ListTaskPRAutomationOptionsByTaskIDs(ctx, ids)
	if err != nil {
		return "", false, err
	}
	revisions := makeInboxTaskRevisions(rows, tasks, options, workspace, fingerprint, &settingsCopy, s.now())
	revision, available := revisions[taskID]
	return revision, available, nil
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
	byTask := make(map[string]taskmodels.InboxItemSidecar)
	ids := make([]string, 0)
	for _, sidecar := range sidecars {
		if sidecar.Kind != taskmodels.InboxItemKindPullRequest {
			continue
		}
		byTask[sidecar.Key] = sidecar
		ids = append(ids, sidecar.Key)
	}
	if len(ids) == 0 {
		return hidden, nil, nil
	}
	rows, err := s.store.listInboxCandidatesFiltered(ctx, workspace, inboxAttentionCursor{}, 0, ids, nil)
	if err != nil {
		return nil, nil, err
	}
	if len(rows) == 0 {
		return hidden, nil, nil
	}
	if s.inboxTaskReader == nil {
		return nil, nil, errInboxTaskReaderUnavailable
	}
	tasks, err := s.inboxTaskReader.LoadPRInboxTaskState(ctx, inboxTaskIDs(rows))
	if err != nil {
		return nil, nil, err
	}
	options, err := s.store.ListTaskPRAutomationOptionsByTaskIDs(ctx, inboxTaskIDs(rows))
	if err != nil {
		return nil, nil, err
	}
	revisions := makeInboxTaskRevisions(rows, tasks, options, workspace, fingerprint, settings, s.now())
	for taskID, sidecar := range byTask {
		revision := revisions[taskID]
		if revision == "" || revision != sidecar.Revision {
			continue
		}
		hidden[taskID] = InboxAttentionHidden{State: sidecar.State, SnoozeUntil: sidecar.SnoozeUntil}
	}
	return hidden, sortedInboxHiddenTaskIDs(hidden), nil
}

func makeInboxTaskRevisions(
	rows []*TaskPR,
	tasks map[string]taskmodels.PRInboxTaskState,
	options map[string][]*TaskPRAutomationOptions,
	workspace, fingerprint string,
	settings *WorkspaceSettings,
	now time.Time,
) map[string]string {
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
