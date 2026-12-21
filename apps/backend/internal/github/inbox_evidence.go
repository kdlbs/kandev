package github

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
	dbutil "github.com/kandev/kandev/internal/db"
)

// InboxEvidence records facts, never Inbox membership. Missing groups are unknown.
// Review policy and mergeability depend on the base as well as the PR head.
type InboxEvidence struct {
	PreviousHead       *InboxPreviousHead  `json:"previous_head,omitempty"`
	IdentityObservedAt time.Time           `json:"identity_observed_at"`
	BaseSHA            string              `json:"base_sha"`
	Reviews            *InboxEvidenceGroup `json:"reviews,omitempty"` // Requested-review totals.
	ReviewHistory      *InboxEvidenceGroup `json:"review_history,omitempty"`
	ReviewPolicy       *InboxEvidenceGroup `json:"review_policy,omitempty"`
	Checks             *InboxEvidenceGroup `json:"checks,omitempty"`
	Threads            *InboxEvidenceGroup `json:"threads,omitempty"`
	Mergeability       *InboxEvidenceGroup `json:"mergeability,omitempty"`
	Queue              *InboxEvidenceGroup `json:"queue,omitempty"`
	AutoMerge          *InboxEvidenceGroup `json:"auto_merge,omitempty"`
	Workflow           *InboxEvidenceGroup `json:"workflow,omitempty"`
}

// InboxEvidenceGroup stores independent review and merge facts. Request counts
// marked as lower bounds cannot replace a supported higher total.
type InboxEvidenceGroup struct {
	ConnectionFingerprint          string    `json:"connection_fingerprint"`
	HeadSHA                        string    `json:"head_sha"`
	BaseBranch                     string    `json:"base_branch,omitempty"`
	BaseSHA                        string    `json:"base_sha,omitempty"`
	Scope                          string    `json:"scope"`
	ObservedAt                     time.Time `json:"observed_at"`
	Stale                          bool      `json:"stale"`
	ReviewDecision                 *string   `json:"review_decision,omitempty"`
	RequestedReviewCount           *int      `json:"requested_review_count,omitempty"`
	RequestCountPartial            bool      `json:"requested_review_count_is_lower_bound,omitempty"`
	ReviewCount                    *int      `json:"review_count,omitempty"`
	ReviewState                    string    `json:"review_state,omitempty"`
	ChecksState                    string    `json:"checks_state,omitempty"`
	ChecksObservedNone             *bool     `json:"checks_observed_none,omitempty"`
	UnresolvedReviewThreads        *int      `json:"unresolved_review_threads,omitempty"`
	MergeableState                 string    `json:"mergeable_state,omitempty"`
	HasMergeConflicts              *bool     `json:"has_merge_conflicts,omitempty"`
	MergeQueueState                string    `json:"merge_queue_state,omitempty"`
	MergeQueueLastRemovalReason    string    `json:"merge_queue_last_removal_reason,omitempty"`
	MergeQueueLastRemovalBeforeSHA string    `json:"merge_queue_last_removal_before_sha,omitempty"`
	AutoMergeEnabled               *bool     `json:"auto_merge_enabled,omitempty"`
}

// Applicable rejects facts from a different PR head, base, or credential scope.
// An empty scope allows the caller to check identity after authorization separately.
func (g *InboxEvidenceGroup) Applicable(tp *TaskPR, scope string) bool {
	if g == nil || tp == nil || tp.HeadSHA == "" || g.HeadSHA != tp.HeadSHA || g.ObservedAt.IsZero() {
		return false
	}
	if scope != "" && g.Scope != scope {
		return false
	}
	return g.BaseBranch == "" || (g.BaseBranch == tp.BaseBranch && tp.InboxEvidence != nil && g.BaseSHA != "" && g.BaseSHA == tp.InboxEvidence.BaseSHA)
}

func inboxEvidenceScope(ctx context.Context) string {
	fence, ok := ctx.Value(githubOperationFenceKey{}).(githubOperationFence)
	if !ok || fence.resolved == nil {
		return ""
	}
	sum := sha256.Sum256([]byte(fence.resolved.CacheScope))
	return hex.EncodeToString(sum[:])
}

func cloneInboxEvidence(e *InboxEvidence) *InboxEvidence {
	if e == nil {
		return &InboxEvidence{}
	}
	var out InboxEvidence
	_ = json.Unmarshal([]byte(marshalInboxEvidence(e)), &out)
	return &out
}

func inboxNonAutomationOperationFence(ctx context.Context) bool {
	fence, ok := ctx.Value(githubOperationFenceKey{}).(githubOperationFence)
	if !ok || fence.resolved == nil {
		return false
	}
	if fence.resolved.purpose != "" && fence.resolved.purpose != CredentialPurposeAutomation {
		return true
	}
	return fence.resolved.Principal.UserID != ""
}

func resolveTaskPRInboxEvidence(ctx context.Context, tp *TaskPR, status *PRStatus, head string) *InboxEvidence {
	if status == nil || status.PR == nil || status.feedbackOnly || inboxNonAutomationOperationFence(ctx) {
		return tp.InboxEvidence
	}
	pr := status.PR
	next := cloneInboxEvidence(tp.InboxEvidence)
	if status.InboxEvidence != nil {
		next = cloneInboxEvidence(status.InboxEvidence)
	}
	if pr.ObservedAt.After(next.IdentityObservedAt) {
		next.IdentityObservedAt = pr.ObservedAt
	}
	next.BaseSHA = pr.BaseSHA
	if status.InboxEvidence != nil && pr.BaseSHA == "" && pr.BaseBranch == tp.BaseBranch && head == tp.HeadSHA {
		next.BaseSHA = cloneInboxEvidence(tp.InboxEvidence).BaseSHA
	}
	scope := inboxEvidenceScope(ctx)
	fingerprint := inboxEvidenceFingerprint(ctx)
	var requestCount *int
	if pr.RequestedReviewCount != nil && !taskPRReviewObservationIsStale(ctx, tp, status) {
		requestCount = taskPRAcceptedReviewRequestCount(ctx, tp, status, false)
	}
	retainPreviousInboxHead(ctx, tp, next, head)
	invalidateInboxEvidence(next, head, pr.BaseBranch, scope)
	if status.InboxEvidence != nil {
		clearResolvedPreviousInboxHead(ctx, tp, status, next, head)
		return next
	}
	populateInboxPRFacts(next, pr, scope, fingerprint)
	populateInboxStatusFacts(next, status, scope, fingerprint, requestCount)
	populateInboxWorkflowFacts(next, status, head, scope, fingerprint)
	clearResolvedPreviousInboxHead(ctx, tp, status, next, head)
	return next
}

func inboxGroup(pr *PR, scope, fingerprint string, at time.Time, base bool) *InboxEvidenceGroup {
	if pr.HeadSHA == "" || at.IsZero() || (base && (pr.baseEvidenceUnavailable || pr.BaseBranch == "" || pr.BaseSHA == "")) {
		return nil
	}
	g := &InboxEvidenceGroup{HeadSHA: pr.HeadSHA, Scope: scope, ConnectionFingerprint: fingerprint, ObservedAt: at}
	if base {
		g.BaseBranch, g.BaseSHA = pr.BaseBranch, pr.BaseSHA
	}
	return g
}

func populateInboxPRFacts(e *InboxEvidence, pr *PR, scope, fingerprint string) {
	if !pr.ObservedAt.IsZero() && !pr.AutoMergeObserved {
		e.AutoMerge = nil
	}
	if g := inboxGroup(pr, scope, fingerprint, pr.ObservedAt, true); g != nil {
		g.MergeableState = pr.MergeableState
		g.HasMergeConflicts = observedTaskPRMergeConflict(nil, pr, pr.MergeableState)
		if (g.MergeableState == "" || g.MergeableState == string(WorkflowAttentionUnknown)) && g.HasMergeConflicts == nil && e.Mergeability != nil {
			e.Mergeability.Stale = true
		} else {
			replaceInboxGroup(&e.Mergeability, g)
		}
	}
	if pr.ReviewDecisionObserved {
		if g := inboxGroup(pr, scope, fingerprint, pr.ObservedAt, true); g != nil {
			g.ReviewDecision = pr.ReviewDecision
			replaceInboxGroup(&e.ReviewPolicy, g)
		}
	}
	if pr.AutoMergeObserved {
		if g := inboxGroup(pr, scope, fingerprint, pr.ObservedAt, false); g != nil {
			v := pr.AutoMergeEnabled
			g.AutoMergeEnabled = &v
			replaceInboxGroup(&e.AutoMerge, g)
		}
	}
}

func populateInboxStatusFacts(e *InboxEvidence, status *PRStatus, scope, fingerprint string, requestCount *int) {
	pr := status.PR
	if requestCount != nil {
		if g := inboxGroup(pr, scope, fingerprint, pr.ObservedAt, false); g != nil {
			count := *requestCount
			g.RequestedReviewCount = &count
			g.RequestCountPartial = taskPRRequestCountPartial(pr)
			replaceInboxGroup(&e.Reviews, g)
		}
	}
	if status.ReviewCountsPopulated {
		if g := inboxGroup(pr, scope, fingerprint, reviewHistoryObservedAt(status), false); g != nil {
			count := status.ReviewCount
			g.ReviewCount = &count
			g.ReviewState = status.ReviewState
			// Pending is derived from request evidence, not submitted review history.
			if g.ReviewState == computedReviewStatePending {
				g.ReviewState = ""
			}
			replaceInboxGroup(&e.ReviewHistory, g)
		}
	}
	if status.ChecksPopulated || status.ChecksState != "" || status.ChecksObservedNone != nil {
		if g := inboxGroup(pr, scope, fingerprint, status.ObservedAt, false); g != nil {
			g.ChecksState, g.ChecksObservedNone = status.ChecksState, status.ChecksObservedNone
			replaceInboxGroup(&e.Checks, g)
		}
	}
	if status.UnresolvedReviewThreadsPopulated {
		if g := inboxGroup(pr, scope, fingerprint, status.ObservedAt, false); g != nil {
			v := status.UnresolvedReviewThreads
			g.UnresolvedReviewThreads = &v
			replaceInboxGroup(&e.Threads, g)
		}
	}
	if status.mergeQueuePopulated {
		if g := inboxGroup(pr, scope, fingerprint, status.ObservedAt, false); g != nil {
			g.MergeQueueState = status.MergeQueueState
			g.MergeQueueLastRemovalReason, g.MergeQueueLastRemovalBeforeSHA = status.MergeQueueLastRemovalReason, status.MergeQueueLastRemovalBeforeSHA
			replaceInboxGroup(&e.Queue, g)
		}
	}
}

func reviewHistoryObservedAt(status *PRStatus) time.Time {
	if status == nil {
		return time.Time{}
	}
	if status.InboxEvidence != nil && status.InboxEvidence.ReviewHistory != nil &&
		status.InboxEvidence.ReviewHistory.ReviewCount != nil {
		return status.InboxEvidence.ReviewHistory.ObservedAt
	}
	if status.PR != nil && !status.PR.ObservedAt.IsZero() {
		return status.PR.ObservedAt
	}
	return status.ObservedAt
}

func marshalInboxEvidence(e *InboxEvidence) string {
	if e == nil {
		return ""
	}
	b, _ := json.Marshal(e)
	return string(b)
}

func hydrateTaskPRInboxEvidence(tp *TaskPR) error {
	if tp == nil {
		return nil
	}
	tp.InboxEvidence = nil
	tp.ReviewDecisionRequired = nil
	if strings.TrimSpace(tp.InboxEvidenceJSON) == "" {
		return nil
	}
	if err := json.Unmarshal([]byte(tp.InboxEvidenceJSON), &tp.InboxEvidence); err != nil {
		return fmt.Errorf("decode task PR inbox evidence: %w", err)
	}
	tp.ReviewDecisionRequired = taskPRReviewDecisionRequired(tp)
	return nil
}

func taskPRReviewDecisionRequired(tp *TaskPR) *bool {
	if tp == nil || tp.InboxEvidence == nil || tp.InboxEvidence.ReviewPolicy == nil {
		return nil
	}
	group := tp.InboxEvidence.ReviewPolicy
	if group.Stale || !group.Applicable(tp, "") || group.ReviewDecision == nil {
		return nil
	}
	switch strings.ToUpper(strings.TrimSpace(*group.ReviewDecision)) {
	case inboxReviewRequired:
		unmet := true
		return &unmet
	case reviewStateApproved:
		unmet := false
		return &unmet
	default:
		return nil
	}
}

func inboxEvidenceSemanticEqual(a, b *InboxEvidence) bool {
	left, right := cloneInboxEvidence(a), cloneInboxEvidence(b)
	left.IdentityObservedAt, right.IdentityObservedAt = time.Time{}, time.Time{}
	for _, e := range []*InboxEvidence{left, right} {
		for _, g := range []*InboxEvidenceGroup{e.Reviews, e.ReviewHistory, e.ReviewPolicy, e.Checks, e.Threads, e.Mergeability, e.Queue, e.AutoMerge, e.Workflow} {
			if g != nil {
				g.ObservedAt = time.Time{}
			}
		}
	}
	return marshalInboxEvidence(left) == marshalInboxEvidence(right)
}

func (s *Store) addTaskPRInboxEvidenceColumn() error {
	cols, err := s.tableColumns("github_task_prs")
	if err != nil {
		return err
	}
	if _, ok := cols["inbox_evidence"]; ok {
		return nil
	}
	_, err = s.db.Exec(schemaSQLForDriver(`ALTER TABLE github_task_prs ADD COLUMN inbox_evidence TEXT NOT NULL DEFAULT ''`, s.db.DriverName()))
	if err != nil && !dbutil.IsDuplicateColumnError(err) {
		return fmt.Errorf("add github_task_prs.inbox_evidence: %w", err)
	}
	return nil
}

func (raw *batchedPRResult) UnmarshalJSON(data []byte) error {
	type plain batchedPRResult
	var value plain
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	*raw = batchedPRResult(value)
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	_, raw.autoMergeObserved = fields["autoMergeRequest"]
	_, raw.reviewDecisionObserved = fields["reviewDecision"]
	if err := populateBatchedInboxFieldPresence(raw, fields); err != nil {
		return err
	}
	connection, reviewHistoryValid := decodeReviewHistoryConnection(fields["reviews"])
	raw.reviewHistoryPopulated = reviewHistoryValid && !*connection.PageInfo.HasPreviousPage &&
		*connection.TotalCount == len(connection.Nodes)
	raw.reviewHistoryContinuationAvailable = reviewHistoryValid && *connection.PageInfo.HasPreviousPage
	raw.reviewThreadsPopulated = graphQLReviewThreadConnectionComplete(fields["reviewThreads"])
	raw.reviewThreadsContinuationAvailable = graphQLReviewThreadContinuationAvailable(fields["reviewThreads"])
	return nil
}

func decodeReviewHistoryConnection(value json.RawMessage) (reviewHistoryConnection, bool) {
	if isNullGraphQLValue(value) {
		return reviewHistoryConnection{}, false
	}
	var connection reviewHistoryConnection
	if err := json.Unmarshal(value, &connection); err != nil || connection.TotalCount == nil ||
		*connection.TotalCount < 0 || connection.Nodes == nil || connection.PageInfo.HasPreviousPage == nil ||
		*connection.TotalCount < len(connection.Nodes) {
		return reviewHistoryConnection{}, false
	}
	for _, node := range connection.Nodes {
		if !knownGraphQLReviewState(node.State) {
			return reviewHistoryConnection{}, false
		}
	}
	if *connection.PageInfo.HasPreviousPage &&
		(*connection.TotalCount == len(connection.Nodes) || connection.PageInfo.StartCursor == nil ||
			strings.TrimSpace(*connection.PageInfo.StartCursor) == "") {
		return reviewHistoryConnection{}, false
	}
	return connection, true
}

func graphQLConnectionNodes(value json.RawMessage) ([]json.RawMessage, json.RawMessage, bool) {
	if len(value) == 0 || string(value) == jsonNullLiteral {
		return nil, nil, false
	}
	var connection struct {
		Nodes    json.RawMessage `json:"nodes"`
		PageInfo json.RawMessage `json:"pageInfo"`
	}
	if err := json.Unmarshal(value, &connection); err != nil || len(connection.Nodes) == 0 ||
		string(connection.Nodes) == jsonNullLiteral || len(connection.PageInfo) == 0 || string(connection.PageInfo) == jsonNullLiteral {
		return nil, nil, false
	}
	var nodes []json.RawMessage
	if err := json.Unmarshal(connection.Nodes, &nodes); err != nil || nodes == nil {
		return nil, nil, false
	}
	return nodes, connection.PageInfo, true
}

func graphQLNodesComplete(nodes []json.RawMessage, complete func(json.RawMessage) bool) bool {
	for _, node := range nodes {
		if !complete(node) {
			return false
		}
	}
	return true
}

func knownGraphQLReviewState(state string) bool {
	switch strings.ToUpper(strings.TrimSpace(state)) {
	case reviewStateApproved, reviewStateChangesRequested, reviewStateCommented, reviewStatePending, "DISMISSED":
		return true
	default:
		return false
	}
}

func graphQLReviewThreadConnectionComplete(value json.RawMessage) bool {
	nodes, hasNextPage, _, validPage := decodeGraphQLReviewThreadPage(value)
	totalCount, validCount := graphQLReviewThreadTotalCount(value)
	if !validPage || !validCount || hasNextPage {
		return false
	}
	return totalCount == len(nodes)
}

func graphQLReviewThreadContinuationAvailable(value json.RawMessage) bool {
	nodes, hasNextPage, endCursor, validPage := decodeGraphQLReviewThreadPage(value)
	totalCount, validCount := graphQLReviewThreadTotalCount(value)
	return validPage && validCount && hasNextPage && totalCount > len(nodes) && strings.TrimSpace(endCursor) != ""
}

func graphQLReviewThreadTotalCount(value json.RawMessage) (int, bool) {
	var info struct {
		TotalCount *int `json:"totalCount"`
	}
	if err := json.Unmarshal(value, &info); err != nil || info.TotalCount == nil || *info.TotalCount < 0 {
		return 0, false
	}
	return *info.TotalCount, true
}

func decodeGraphQLReviewThreadPage(value json.RawMessage) ([]reviewThreadNode, bool, string, bool) {
	rawNodes, rawPageInfo, ok := graphQLConnectionNodes(value)
	if !ok || !graphQLNodesComplete(rawNodes, graphQLReviewThreadNodeComplete) {
		return nil, false, "", false
	}
	var info struct {
		HasNextPage *bool   `json:"hasNextPage"`
		EndCursor   *string `json:"endCursor"`
	}
	if err := json.Unmarshal(rawPageInfo, &info); err != nil || info.HasNextPage == nil {
		return nil, false, "", false
	}
	var decoded struct {
		Nodes []reviewThreadNode `json:"nodes"`
	}
	if err := json.Unmarshal(value, &decoded); err != nil || decoded.Nodes == nil {
		return nil, false, "", false
	}
	endCursor := ""
	if info.EndCursor != nil {
		endCursor = *info.EndCursor
	}
	return decoded.Nodes, *info.HasNextPage, endCursor, true
}

func graphQLReviewThreadNodeComplete(node json.RawMessage) bool {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(node, &fields); err != nil || fields == nil {
		return false
	}
	resolved, ok := fields["isResolved"]
	if !ok || len(resolved) == 0 || string(resolved) == jsonNullLiteral {
		return false
	}
	var isResolved bool
	return json.Unmarshal(resolved, &isResolved) == nil
}

type inboxEvidenceFingerprintKey struct{}

func withInboxEvidenceFingerprint(ctx context.Context) context.Context {
	if _, captured := ctx.Value(inboxEvidenceFingerprintKey{}).(string); captured {
		return ctx
	}
	fence, ok := ctx.Value(githubOperationFenceKey{}).(githubOperationFence)
	if !ok || fence.service == nil {
		return ctx
	}
	value, err := fence.service.WorkspaceConnectionFingerprint(ctx, fence.workspaceID)
	if err == nil {
		err = requireGitHubOperationCurrent(ctx)
	}
	if err != nil {
		value = ""
	}
	return context.WithValue(ctx, inboxEvidenceFingerprintKey{}, value)
}
func inboxEvidenceFingerprint(ctx context.Context) string {
	value, _ := ctx.Value(inboxEvidenceFingerprintKey{}).(string)
	return value
}

// MarkTaskPRInboxEvidenceStale qualifies only facts preceding the failed
// attempt start. Capture attemptedAt before provider I/O so a delayed failure
// cannot stale a newer successful observation. Concurrent commits use a CAS.
func (s *Store) MarkTaskPRInboxEvidenceStale(ctx context.Context, id, expectedHead, scope, fingerprint string, attemptedAt time.Time) (*TaskPR, bool, error) {
	if expectedHead == "" || attemptedAt.IsZero() {
		return nil, false, nil
	}
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = tx.Rollback() }()
	var row TaskPR
	if err = tx.GetContext(ctx, &row, tx.Rebind(`SELECT `+taskPRColumns+` FROM github_task_prs WHERE id = ? AND head_sha = ? AND detached_at IS NULL`), id, expectedHead); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, false, nil
		}
		return nil, false, err
	}
	if err = hydrateTaskPRMetadata(&row); err != nil {
		return nil, false, err
	}
	next := cloneInboxEvidence(row.InboxEvidence)
	markInboxGroupsStale(next, expectedHead, scope, fingerprint, attemptedAt)
	if inboxEvidenceSemanticEqual(row.InboxEvidence, next) {
		return nil, false, nil
	}
	result, err := tx.ExecContext(ctx, tx.Rebind(`UPDATE github_task_prs SET inbox_evidence = ? WHERE id = ? AND head_sha = ? AND inbox_evidence = ? AND detached_at IS NULL`), marshalInboxEvidence(next), id, expectedHead, row.InboxEvidenceJSON)
	if err != nil {
		return nil, false, err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return nil, false, err
	}
	if err = tx.Commit(); err != nil {
		return nil, false, err
	}
	if n == 0 {
		return nil, false, nil
	}
	stored, err := s.GetTaskPRByID(ctx, id)
	return stored, true, err
}

func inboxEvidenceRejectsStatus(tp *TaskPR, status *PRStatus) bool {
	if tp == nil || tp.InboxEvidence == nil || status == nil || status.PR == nil || status.PR.ObservedAt.IsZero() {
		return false
	}
	pr := status.PR
	return pr.ObservedAt.Before(tp.InboxEvidence.IdentityObservedAt) && (pr.HeadSHA != tp.HeadSHA || pr.BaseBranch != tp.BaseBranch || pr.BaseSHA != tp.InboxEvidence.BaseSHA || pr.State != tp.State)
}

func fenceInboxEvidenceUpdate(ctx context.Context, tx *sqlx.Tx, tp *TaskPR) error {
	var outgoing TaskPR
	query := `SELECT ` + taskPRColumns + ` FROM github_task_prs WHERE id = ?`
	query += taskPRRowLockClause(tx)
	err := tx.GetContext(ctx, &outgoing, tx.Rebind(query), tp.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if err = hydrateTaskPRMetadata(&outgoing); err != nil {
		return err
	}
	mergeLockedInboxEvidence(ctx, &outgoing, tp)
	return nil
}

func (raw *ghPR) UnmarshalJSON(data []byte) error {
	type plain ghPR
	var value plain
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	*raw = ghPR(value)
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	_, raw.autoMergeObserved = fields["autoMergeRequest"]
	raw.requestedReviewsObserved = observedJSONArrayField(fields, "reviewRequests")
	_, raw.reviewDecisionObserved = fields["reviewDecision"]
	return nil
}

func observedRequestedReviewCount(count int, observed bool) *int {
	if !observed {
		return nil
	}
	return &count
}

func observedJSONArrayField(fields map[string]json.RawMessage, name string) bool {
	value, exists := fields[name]
	if !exists || len(value) == 0 {
		return false
	}
	var items []json.RawMessage
	return json.Unmarshal(value, &items) == nil && items != nil
}

func replaceInboxGroup(target **InboxEvidenceGroup, fresh *InboxEvidenceGroup) {
	if *target == nil || !fresh.ObservedAt.Before((*target).ObservedAt) {
		*target = fresh
	}
}

func (raw *batchedBranchPRNode) UnmarshalJSON(data []byte) error {
	var identity struct {
		Number int `json:"number"`
	}
	if err := json.Unmarshal(data, &identity); err != nil {
		return err
	}
	raw.Number = identity.Number
	return raw.batchedPRResult.UnmarshalJSON(data)
}

func invalidateInboxEvidence(next *InboxEvidence, head, baseBranch, scope string) {
	for _, group := range []**InboxEvidenceGroup{&next.Reviews, &next.ReviewHistory, &next.ReviewPolicy, &next.Checks, &next.Threads, &next.Mergeability, &next.Queue, &next.AutoMerge, &next.Workflow} {
		g := *group
		if g == nil {
			continue
		}
		if head == "" || g.HeadSHA != head || (scope != "" && g.Scope != scope) ||
			(g.BaseBranch != "" && (g.BaseBranch != baseBranch || g.BaseSHA != next.BaseSHA || next.BaseSHA == "")) {
			*group = nil
		}
	}
}

func markInboxGroupsStale(next *InboxEvidence, expectedHead, scope, fingerprint string, failedAt time.Time) {
	for _, g := range []*InboxEvidenceGroup{next.Reviews, next.ReviewHistory, next.ReviewPolicy, next.Checks, next.Threads, next.Mergeability, next.Queue, next.AutoMerge, next.Workflow} {
		if g != nil && g.HeadSHA == expectedHead && !g.ObservedAt.After(failedAt) && (scope == "" || g.Scope == scope) && (fingerprint == "" || g.ConnectionFingerprint == fingerprint) {
			g.Stale = true
		}
	}
}

func taskPRRowLockClause(tx *sqlx.Tx) string {
	if tx.DriverName() == "pgx" {
		return " FOR UPDATE"
	}
	return ""
}

func populateBatchedInboxFieldPresence(raw *batchedPRResult, fields map[string]json.RawMessage) error {
	var requests struct {
		TotalCount *int `json:"totalCount"`
	}
	if value := fields["reviewRequests"]; len(value) > 0 {
		if err := json.Unmarshal(value, &requests); err != nil {
			return err
		}
	}
	raw.requestedReviewsObserved = requests.TotalCount != nil
	var commits struct {
		Nodes []struct {
			Commit map[string]json.RawMessage `json:"commit"`
		} `json:"nodes"`
	}
	if value := fields["commits"]; len(value) > 0 {
		if err := json.Unmarshal(value, &commits); err != nil {
			return err
		}
	}
	if len(commits.Nodes) > 0 {
		if value, ok := commits.Nodes[0].Commit["statusCheckRollup"]; ok {
			none := string(value) == "null"
			raw.checksObservedNone = &none
		}
	}
	return nil
}

func stampInboxPRBatch(statuses map[string]*PRStatus, refs []graphQLPRRef, at time.Time) {
	for _, ref := range refs {
		stampInboxStatusTime(statuses[prStatusCacheKey(ref.Owner, ref.Repo, ref.Number)], at)
	}
}
func stampInboxBranchBatch(statuses map[string]*PRStatus, refs []graphQLBranchRef, at time.Time) {
	for _, ref := range refs {
		stampInboxStatusTime(statuses[graphqlBranchKey(ref.Owner, ref.Repo, ref.Branch)], at)
	}
}
func stampInboxStatusTime(status *PRStatus, at time.Time) {
	if status != nil && status.PR != nil {
		status.PR.ObservedAt = at
		status.ObservedAt = at
	}
}

func populateInboxWorkflowFacts(e *InboxEvidence, status *PRStatus, head, scope, fingerprint string) {
	if !status.WorkflowAttentionPopulated {
		return
	}
	incoming := status.WorkflowAttention
	if incoming == nil || incoming.State == WorkflowAttentionUnknown {
		if e.Workflow != nil {
			e.Workflow.Stale = true
		}
		return
	}
	if incoming.HeadSHA != "" && incoming.HeadSHA != head {
		e.Workflow = nil
		return
	}
	e.Workflow = inboxGroup(&PR{HeadSHA: head}, scope, fingerprint, incoming.ObservedAt, false)
	if e.Workflow != nil {
		e.Workflow.Stale = incoming.Stale
	}
}

func resolveInboxWorkflowEvidence(ctx context.Context, previous *TaskPR, status *PRStatus, head string) *InboxEvidence {
	next := cloneInboxEvidence(previous.InboxEvidence)
	scope, fingerprint := inboxEvidenceScope(ctx), inboxEvidenceFingerprint(ctx)
	if g := next.Workflow; g != nil {
		if g.HeadSHA != head || (scope != "" && g.Scope != scope) || (fingerprint != "" && g.ConnectionFingerprint != fingerprint) {
			next.Workflow = nil
		}
	}
	populateInboxWorkflowFacts(next, status, head, scope, fingerprint)
	clearResolvedPreviousInboxHead(ctx, previous, status, next, head)
	return next
}

func inboxWorkflowFreshnessChanged(previous, next *InboxEvidence) bool {
	return previous != nil && next != nil && previous.Workflow != nil && next.Workflow != nil && next.Workflow.ObservedAt.Sub(previous.Workflow.ObservedAt) > PRSyncFreshnessWindow
}

func getTaskPRWorkflowObservationTx(ctx context.Context, tx *sqlx.Tx, taskID, repositoryID string, number int, head string) (*TaskPR, error) {
	var row TaskPR
	err := tx.GetContext(ctx, &row, tx.Rebind(`SELECT `+taskPRColumns+` FROM github_task_prs
 WHERE task_id = ? AND repository_id = ? AND pr_number = ? AND detached_at IS NULL LIMIT 1`+taskPRRowLockClause(tx)), taskID, repositoryID, number)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if row.HeadSHA != head {
		return nil, nil
	}
	if err = hydrateTaskPRMetadata(&row); err != nil {
		return nil, err
	}
	return &row, nil
}

func inboxWorkflowObservationChanged(previous *TaskPR, resolved *WorkflowAttention, next *InboxEvidence) bool {
	return !workflowAttentionSemanticEqual(previous.WorkflowAttention, resolved) || !inboxEvidenceSemanticEqual(previous.InboxEvidence, next) || inboxWorkflowFreshnessChanged(previous.InboxEvidence, next)
}

// mergeLockedInboxEvidence preserves independently observed groups while the row is locked.
func mergeLockedInboxEvidence(ctx context.Context, current, next *TaskPR) {
	if current.InboxEvidence == nil {
		if next.InboxEvidence != nil {
			preservePartialReviewRequestCount(ctx, current, next, next.InboxEvidence.Reviews)
		}
		return
	}
	if next.InboxEvidence == nil {
		next.InboxEvidence = cloneInboxEvidence(current.InboxEvidence)
		return
	}
	incoming := cloneInboxEvidence(next.InboxEvidence)
	incomingWorkflow := cloneWorkflowAttention(next.WorkflowAttention)
	if !incoming.IdentityObservedAt.IsZero() && incoming.IdentityObservedAt.Before(current.InboxEvidence.IdentityObservedAt) {
		*next = *current
		next.InboxEvidence = cloneInboxEvidence(current.InboxEvidence)
	}
	if current.HeadSHA != next.HeadSHA {
		return
	}
	prior := current.InboxEvidence
	groups := []struct {
		previous *InboxEvidenceGroup
		target   **InboxEvidenceGroup
	}{
		{prior.Reviews, &next.InboxEvidence.Reviews}, {prior.ReviewHistory, &next.InboxEvidence.ReviewHistory},
		{prior.ReviewPolicy, &next.InboxEvidence.ReviewPolicy},
		{prior.Checks, &next.InboxEvidence.Checks}, {prior.Threads, &next.InboxEvidence.Threads},
		{prior.Mergeability, &next.InboxEvidence.Mergeability}, {prior.Queue, &next.InboxEvidence.Queue},
		{prior.AutoMerge, &next.InboxEvidence.AutoMerge}, {prior.Workflow, &next.InboxEvidence.Workflow},
	}
	candidates := []*InboxEvidenceGroup{incoming.Reviews, incoming.ReviewHistory, incoming.ReviewPolicy, incoming.Checks, incoming.Threads, incoming.Mergeability, incoming.Queue, incoming.AutoMerge, incoming.Workflow}
	for i, pair := range groups {
		mergeLockedInboxGroup(ctx, next, pair.previous, pair.target, candidates[i], incoming.IdentityObservedAt)
	}
	preservePartialReviewRequestCount(ctx, current, next, incoming.Reviews)
	switch next.InboxEvidence.Workflow {
	case prior.Workflow:
		next.WorkflowAttention = cloneWorkflowAttention(current.WorkflowAttention)
	case incoming.Workflow:
		next.WorkflowAttention = incomingWorkflow
	}
}

func mergeLockedInboxGroup(ctx context.Context, row *TaskPR, previous *InboxEvidenceGroup, target **InboxEvidenceGroup, candidate *InboxEvidenceGroup, identityAt time.Time) {
	valid := func(group *InboxEvidenceGroup) bool {
		return group.Applicable(row, inboxEvidenceScope(ctx)) && (inboxEvidenceFingerprint(ctx) == "" || group.ConnectionFingerprint == inboxEvidenceFingerprint(ctx))
	}
	if valid(candidate) {
		candidate = preserveOlderReviewRequestCount(previous, candidate, valid(previous))
		if *target == nil || candidate.ObservedAt.After((*target).ObservedAt) {
			*target = candidate
		}
	}
	if !valid(previous) {
		return
	}
	boundary := identityAt
	if *target != nil {
		boundary = (*target).ObservedAt
	}
	if previous.ObservedAt.After(boundary) {
		*target = previous
	}
}

func preserveOlderReviewRequestCount(previous, candidate *InboxEvidenceGroup, previousValid bool) *InboxEvidenceGroup {
	if candidate == nil || !candidate.RequestCountPartial || candidate.RequestedReviewCount == nil ||
		!previousValid || previous.RequestedReviewCount == nil || candidate.HeadSHA != previous.HeadSHA ||
		candidate.Scope != previous.Scope || candidate.ConnectionFingerprint != previous.ConnectionFingerprint ||
		*previous.RequestedReviewCount <= *candidate.RequestedReviewCount {
		return candidate
	}
	merged := *candidate
	count := *previous.RequestedReviewCount
	merged.RequestedReviewCount = &count
	return &merged
}

func preservePartialReviewRequestCount(ctx context.Context, current, next *TaskPR, candidate *InboxEvidenceGroup) {
	if !partialReviewRequestCandidateApplies(ctx, current, next, candidate) {
		return
	}
	count := maxReviewRequestCount(*candidate.RequestedReviewCount, taskPRPreviousReviewRequestCount(ctx, current), next.PendingReviewCount)
	if group := matchingPartialReviewRequestGroup(next.InboxEvidence.Reviews, candidate); group != nil {
		if group.RequestedReviewCount != nil {
			count = maxReviewRequestCount(count, *group.RequestedReviewCount)
		}
		group.RequestedReviewCount = &count
	}
	next.PendingReviewCount = count
}

func partialReviewRequestCandidateApplies(ctx context.Context, current, next *TaskPR, candidate *InboxEvidenceGroup) bool {
	if current == nil || next == nil || candidate == nil || !candidate.RequestCountPartial || candidate.RequestedReviewCount == nil {
		return false
	}
	if current.HeadSHA == "" || current.HeadSHA != next.HeadSHA || current.HeadSHA != candidate.HeadSHA {
		return false
	}
	if !candidate.Applicable(next, inboxEvidenceScope(ctx)) {
		return false
	}
	fingerprint := inboxEvidenceFingerprint(ctx)
	return fingerprint == "" || candidate.ConnectionFingerprint == fingerprint
}

func matchingPartialReviewRequestGroup(group, candidate *InboxEvidenceGroup) *InboxEvidenceGroup {
	if group == nil || !group.RequestCountPartial || group.HeadSHA != candidate.HeadSHA ||
		group.Scope != candidate.Scope || group.ConnectionFingerprint != candidate.ConnectionFingerprint {
		return nil
	}
	return group
}

func maxReviewRequestCount(counts ...int) int {
	maximum := 0
	for _, count := range counts {
		if count > maximum {
			maximum = count
		}
	}
	return maximum
}
