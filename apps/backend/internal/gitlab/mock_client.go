package gitlab

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

const mockDefaultUsername = "kandev-tester"

// MockClient is an in-memory GitLab client used by E2E tests.
// Activated when KANDEV_MOCK_GITLAB=true. It serves a small fixed set of
// MRs/issues/discussions plus accepts dynamic seeding via mock_controller.
//
// The mock intentionally implements the full Client interface but covers
// only the fields E2E flows exercise — the goal is to drive UI tests, not
// to emulate GitLab faithfully.
type MockClient struct {
	host string

	mu         sync.Mutex
	username   string
	observedAt time.Time
	// seededProjects are ordered most recently active first. When empty, the
	// mock serves the built-in kandev/sample project.
	seededProjects []Project
	mrs            map[mockMRKey]*MR
	discussions    map[mockMRKey][]MRDiscussion
	files          map[mockMRKey][]MRFile
	commits        map[mockMRKey][]MRCommitInfo
	// pipelines is keyed by project — ListPipelines below returns the
	// project's seeded set regardless of branch or iid, matching the
	// real PATClient.ListPipelines flow (one MR head ref → all
	// pipelines for that project). Keying by mockMRKey here would
	// make iteration order matter when multiple MRs share a project.
	pipelines map[string][]Pipeline
	// pipelineJobs is keyed by pipeline ID (unique across projects in the
	// mock's fixture data), mirroring the real API's per-pipeline jobs
	// endpoint.
	pipelineJobs map[int64][]PipelineJob
	// approvals tracks who has approved each MR. requiredApprovals tracks
	// the project-level required-count GitLab returns alongside the
	// approved_by list. Both are seeded separately because the GitLab
	// /approvals endpoint conflates them on one payload — the mock keeps
	// them split so tests can express e.g. "2 approvals required, 1 given".
	approvals          map[mockMRKey][]MRApproval
	requiredApprovals  map[mockMRKey]int
	issues             map[mockIssueKey]*Issue
	branches           map[string][]RepoBranch
	repoFiles          map[mockRepoFileKey][]byte
	members            map[string][]ProjectMember
	mrSubscriptions    map[mockMRKey]bool
	issueSubscriptions map[mockIssueKey]bool
	// readyFeedbackReads counts GetMRFeedback calls per MR after MarkMRReady
	// wrote its title; an MR is present only after that write.
	readyFeedbackReads map[mockMRKey]int
	nextMRIID          int
}

const (
	mockMRStatusChecking  = "checking"
	mockMRStatusMergeable = "mergeable"
)

type mockMRKey struct {
	Project string
	IID     int
}

type mockIssueKey struct {
	Project string
	IID     int
}

// mockRepoFileKey identifies a seeded repository file. Ref is part of the key
// so a test can seed different content per branch.
type mockRepoFileKey struct {
	Project string
	Ref     string
	Path    string
}

// NewMockClient builds a fresh mock with a small canned dataset.
func NewMockClient(host string) *MockClient {
	if host == "" {
		host = DefaultHost
	}
	c := &MockClient{host: host}
	c.resetLocked()
	return c
}

// Reset clears all provider state so consecutive E2E tests sharing one
// backend worker cannot observe each other's seeded or mutated GitLab data.
func (c *MockClient) Reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.resetLocked()
}

func (c *MockClient) resetLocked() {
	c.username = mockDefaultUsername
	c.seededProjects = nil
	c.mrs = make(map[mockMRKey]*MR)
	c.discussions = make(map[mockMRKey][]MRDiscussion)
	c.files = make(map[mockMRKey][]MRFile)
	c.commits = make(map[mockMRKey][]MRCommitInfo)
	c.pipelines = make(map[string][]Pipeline)
	c.pipelineJobs = make(map[int64][]PipelineJob)
	c.approvals = make(map[mockMRKey][]MRApproval)
	c.requiredApprovals = make(map[mockMRKey]int)
	c.issues = make(map[mockIssueKey]*Issue)
	c.branches = make(map[string][]RepoBranch)
	c.repoFiles = make(map[mockRepoFileKey][]byte)
	c.members = make(map[string][]ProjectMember)
	c.mrSubscriptions = make(map[mockMRKey]bool)
	c.issueSubscriptions = make(map[mockIssueKey]bool)
	c.readyFeedbackReads = make(map[mockMRKey]int)
	c.nextMRIID = 100
}

// SeedProjectMembers sets the reviewer candidates for a project.
func (c *MockClient) SeedProjectMembers(projectPath string, members []ProjectMember) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.members[projectPath] = append([]ProjectMember(nil), members...)
}

// SetUser overrides the authenticated user reported by the mock.
func (c *MockClient) SetUser(username string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.username = username
}

// SeedMR registers an MR for (projectPath, iid). If iid == 0 the mock
// assigns one and returns it. The MR is stored verbatim.
func (c *MockClient) SeedMR(projectPath string, mr *MR) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	iid := mr.IID
	if iid == 0 {
		iid = c.nextMRIID
		c.nextMRIID++
		mr.IID = iid
	}
	mr.ProjectPath = projectPath
	c.mrs[mockMRKey{Project: projectPath, IID: iid}] = mr
	return iid
}

// SeedDiscussions sets the discussions returned for an MR.
func (c *MockClient) SeedDiscussions(projectPath string, iid int, discussions []MRDiscussion) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.discussions[mockMRKey{Project: projectPath, IID: iid}] = discussions
}

// SeedFiles sets the file changes returned for an MR.
func (c *MockClient) SeedFiles(projectPath string, iid int, files []MRFile) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.files[mockMRKey{Project: projectPath, IID: iid}] = append([]MRFile(nil), files...)
}

// SeedCommits sets the commits returned for an MR.
func (c *MockClient) SeedCommits(projectPath string, iid int, commits []MRCommitInfo) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.commits[mockMRKey{Project: projectPath, IID: iid}] = append([]MRCommitInfo(nil), commits...)
}

// SeedIssue registers an issue.
func (c *MockClient) SeedIssue(projectPath string, issue *Issue) {
	c.mu.Lock()
	defer c.mu.Unlock()
	issue.ProjectPath = projectPath
	c.issues[mockIssueKey{Project: projectPath, IID: issue.IID}] = issue
}

// SeedBranches sets the branches returned for a project.
func (c *MockClient) SeedBranches(projectPath string, branches []RepoBranch) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.branches[projectPath] = branches
}

// SeedPipelines registers the pipelines returned for projectPath.
// The mock's ListPipelines returns every pipeline seeded under the project
// regardless of branch, mirroring how the real PATClient surfaces a single
// project-level pipeline list. Keyed by project (not MR iid) so two MRs in
// the same project share one canonical list — calling SeedPipelines twice
// overwrites rather than racing on map iteration order.
func (c *MockClient) SeedPipelines(projectPath string, pipelines []Pipeline) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.pipelines[projectPath] = pipelines
}

// SeedPipelineJobs registers the jobs returned for a given pipeline ID,
// mirroring the real API's per-pipeline jobs endpoint. Seed pipelines with
// SeedPipelines first so the pipeline ID referenced here exists.
func (c *MockClient) SeedPipelineJobs(pipelineID int64, jobs []PipelineJob) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.pipelineJobs[pipelineID] = jobs
}

func (c *MockClient) SetObservedAt(observedAt time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.observedAt = observedAt.UTC()
}

// SeedApprovals registers the approval state for (projectPath, iid):
// the list of who has approved + the required-count for "approved" to
// flip on. Tests can express "1 of 2 approvals" by passing one approver
// and required=2.
func (c *MockClient) SeedApprovals(projectPath string, iid int, approvals []MRApproval, required int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	key := mockMRKey{Project: projectPath, IID: iid}
	c.approvals[key] = approvals
	c.requiredApprovals[key] = required
}

func (c *MockClient) Host() string { return c.host }

func (c *MockClient) IsAuthenticated(context.Context) (bool, error) {
	return true, nil
}

func (c *MockClient) GetAuthenticatedUser(context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.username, nil
}

func (c *MockClient) GetMR(_ context.Context, projectPath string, iid int) (*MR, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	key := mockMRKey{Project: projectPath, IID: iid}
	mr, ok := c.mrs[key]
	if !ok {
		return nil, fmt.Errorf("mock: MR %s!%d not found", projectPath, iid)
	}
	if reads, marked := c.readyFeedbackReads[key]; marked {
		view := *mr
		view.DetailedMergeStatus = mockReadyMergeStatus(reads)
		return &view, nil
	}
	return mr, nil
}

// mockReadyMergeStatus is the merge status an MR reports after Mark as ready:
// "checking" until two feedback reads have been answered, "mergeable" after.
func mockReadyMergeStatus(feedbackReads int) string {
	if feedbackReads < 2 {
		return mockMRStatusChecking
	}
	return mockMRStatusMergeable
}

// MarkMRReady strips the draft marker from the seeded MR's title. Afterwards
// every read reports "checking" until GetMRFeedback has been called twice for
// that MR; no other read advances the transition.
func (c *MockClient) MarkMRReady(ctx context.Context, projectPath string, iid int) (*MR, error) {
	key := mockMRKey{Project: projectPath, IID: iid}
	return markMRReady(
		func() (*MR, error) { return c.GetMR(ctx, projectPath, iid) },
		func(title string) error {
			c.mu.Lock()
			defer c.mu.Unlock()
			mr := c.mrs[key]
			mr.Title = title
			mr.Draft = false
			if mr.DetailedMergeStatus == detailedMergeStatusDraft {
				mr.DetailedMergeStatus = mockMRStatusMergeable
			}
			c.readyFeedbackReads[key] = 0
			return nil
		},
	)
}

func (c *MockClient) FindMRByBranch(_ context.Context, projectPath, branch string) (*MR, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, mr := range c.mrs {
		if mr.ProjectPath == projectPath && mr.HeadBranch == branch && mr.State == mrStateOpen {
			return mr, nil
		}
	}
	return nil, nil
}

func (c *MockClient) ListAuthoredMRs(_ context.Context, projectPath string) ([]*MR, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	user := c.username
	out := []*MR{}
	for _, mr := range c.mrs {
		if mr.ProjectPath == projectPath && mr.AuthorUsername == user {
			out = append(out, mr)
		}
	}
	return out, nil
}

func (c *MockClient) ListReviewRequestedMRs(context.Context, string, string) ([]*MR, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := []*MR{}
	for _, mr := range c.mrs {
		for _, r := range mr.Reviewers {
			if r.Username == c.username {
				out = append(out, mr)
				break
			}
		}
	}
	return out, nil
}

func (c *MockClient) ListUserGroups(context.Context) ([]Group, error) {
	return []Group{{ID: 1, Path: "kandev", Name: "Kandev"}}, nil
}

func (c *MockClient) SearchGroupProjects(context.Context, string, string, int) ([]Project, error) {
	return []Project{}, nil
}

func (c *MockClient) ListMRApprovals(_ context.Context, projectPath string, iid int) ([]MRApproval, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if a, ok := c.approvals[mockMRKey{Project: projectPath, IID: iid}]; ok {
		return a, nil
	}
	return []MRApproval{}, nil
}

func (c *MockClient) ListMRDiscussions(_ context.Context, projectPath string, iid int, _ *time.Time) ([]MRDiscussion, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.discussions[mockMRKey{Project: projectPath, IID: iid}], nil
}

func (c *MockClient) CreateMRDiscussionNote(_ context.Context, projectPath string, iid int, discussionID, body string) (*MRNote, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	key := mockMRKey{Project: projectPath, IID: iid}
	now := time.Now().UTC()
	note := MRNote{
		ID:        now.UnixNano(),
		Author:    c.username,
		Body:      body,
		CreatedAt: now,
		UpdatedAt: now,
	}
	for i, d := range c.discussions[key] {
		if d.ID == discussionID {
			c.discussions[key][i].Notes = append(c.discussions[key][i].Notes, note)
			c.discussions[key][i].UpdatedAt = now
			return &note, nil
		}
	}
	return nil, fmt.Errorf("mock: discussion %s not found", discussionID)
}

func (c *MockClient) ResolveMRDiscussion(_ context.Context, projectPath string, iid int, discussionID string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	key := mockMRKey{Project: projectPath, IID: iid}
	for i, d := range c.discussions[key] {
		if d.ID == discussionID {
			c.discussions[key][i].Resolved = true
			return nil
		}
	}
	return fmt.Errorf("mock: discussion %s not found", discussionID)
}

func (c *MockClient) ListPipelines(_ context.Context, projectPath, _ string) ([]Pipeline, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if p, ok := c.pipelines[projectPath]; ok {
		return p, nil
	}
	return []Pipeline{}, nil
}

func (c *MockClient) ListPipelineJobs(_ context.Context, _ string, pipelineID int64) ([]PipelineJob, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]PipelineJob(nil), c.pipelineJobs[pipelineID]...), nil
}

func (c *MockClient) GetMRFeedback(ctx context.Context, projectPath string, iid int) (*MRFeedback, error) {
	mr, err := c.GetMR(ctx, projectPath, iid)
	if err != nil {
		return nil, err
	}
	d, _ := c.ListMRDiscussions(ctx, projectPath, iid, nil)
	approvals, _ := c.ListMRApprovals(ctx, projectPath, iid)
	// Mirror PATClient.GetMRFeedback: only consider pipelines when the MR
	// actually has a head ref. MockClient.ListPipelines ignores its branch
	// argument and returns every pipeline seeded under the project, so
	// without this guard a fresh MR with no head would still inherit a
	// failing pipeline from a sibling MR in the same project.
	var pipelines []Pipeline
	if mr.HeadSHA != "" || mr.HeadBranch != "" {
		pipelines, _ = c.ListPipelines(ctx, projectPath, mr.HeadBranch)
	}
	if len(pipelines) > 0 {
		// Only overwrite the seeded pipeline's job counts/list when jobs were
		// explicitly seeded via SeedPipelineJobs — see the identical guard
		// (and its rationale) in GetMRStatus above.
		if jobs, _ := c.ListPipelineJobs(ctx, projectPath, pipelines[0].ID); len(jobs) > 0 {
			total, passing, _ := summarizePipelineJobs(jobs)
			pipelines[0].JobsTotal = total
			pipelines[0].JobsPassing = passing
			pipelines[0].Jobs = jobs
		}
	}
	c.mu.Lock()
	if _, marked := c.readyFeedbackReads[mockMRKey{Project: projectPath, IID: iid}]; marked {
		c.readyFeedbackReads[mockMRKey{Project: projectPath, IID: iid}]++
	}
	c.mu.Unlock()
	return &MRFeedback{
		MR:          mr,
		Approvals:   approvals,
		Discussions: d,
		Pipelines:   pipelines,
		HasIssues:   hasOpenDiscussions(d) || pipelineFailing(pipelines),
	}, nil
}

func (c *MockClient) GetMRStatus(ctx context.Context, projectPath string, iid int) (*MRStatus, error) {
	mr, err := c.GetMR(ctx, projectPath, iid)
	if err != nil {
		return nil, err
	}
	var pipelines []Pipeline
	if mr.HeadSHA != "" || mr.HeadBranch != "" {
		pipelines, _ = c.ListPipelines(ctx, projectPath, mr.HeadBranch)
	}
	if len(pipelines) > 0 {
		// Only overwrite the seeded pipeline's job counts when jobs were
		// explicitly seeded via SeedPipelineJobs — tests that seed
		// JobsTotal/JobsPassing directly on the Pipeline (the pre-jobs-API
		// convention) must keep working unchanged.
		if jobs, _ := c.ListPipelineJobs(ctx, projectPath, pipelines[0].ID); len(jobs) > 0 {
			total, passing, _ := summarizePipelineJobs(jobs)
			pipelines[0].JobsTotal = total
			pipelines[0].JobsPassing = passing
			pipelines[0].Jobs = jobs
		}
	}
	latestPipeline := latestPipelineForHead(pipelines, mr.HeadSHA)
	if latestPipeline != nil && len(pipelines) > 0 && latestPipeline.ID != pipelines[0].ID {
		jobs, _ := c.ListPipelineJobs(ctx, projectPath, latestPipeline.ID)
		latestPipeline.Jobs = jobs
	}
	approvals, _ := c.ListMRApprovals(ctx, projectPath, iid)
	c.mu.Lock()
	required := c.requiredApprovals[mockMRKey{Project: projectPath, IID: iid}]
	observedAt := c.observedAt
	c.mu.Unlock()
	if observedAt.IsZero() {
		observedAt = time.Now().UTC()
	}
	pipelineState, jobsTotal, jobsPassing := summarizePipelines(pipelines)
	approvalState := summarizeApprovals(len(approvals), required)
	return &MRStatus{
		ObservedAt:          observedAt,
		MR:                  mr,
		LatestPipeline:      latestPipeline,
		ApprovalState:       approvalState,
		PipelineState:       pipelineState,
		MergeStatus:         mr.MergeStatus,
		ApprovalCount:       len(approvals),
		RequiredApprovals:   required,
		PipelineJobsTotal:   jobsTotal,
		PipelineJobsPassing: jobsPassing,
		DetailedMergeStatus: mr.DetailedMergeStatus,
		ReviewerCount:       len(mr.Reviewers),
		UnapprovedReviewers: countUnapprovedReviewers(mr.Reviewers, approvals),
	}, nil
}

func (c *MockClient) ListMRFiles(_ context.Context, projectPath string, iid int) ([]MRFile, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]MRFile(nil), c.files[mockMRKey{Project: projectPath, IID: iid}]...), nil
}

func (c *MockClient) ListMRCommits(_ context.Context, projectPath string, iid int) ([]MRCommitInfo, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]MRCommitInfo(nil), c.commits[mockMRKey{Project: projectPath, IID: iid}]...), nil
}

func (c *MockClient) SubmitMRApproval(_ context.Context, projectPath string, iid int) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	key := mockMRKey{Project: projectPath, IID: iid}
	if _, ok := c.mrs[key]; !ok {
		return fmt.Errorf("mock: MR %s!%d not found", projectPath, iid)
	}
	for _, approval := range c.approvals[key] {
		if approval.Username == c.username {
			return nil
		}
	}
	c.approvals[key] = append(c.approvals[key], MRApproval{
		Username:  c.username,
		CreatedAt: time.Now().UTC(),
	})
	return nil
}

func (c *MockClient) SubmitMRUnapproval(_ context.Context, projectPath string, iid int) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	key := mockMRKey{Project: projectPath, IID: iid}
	if _, ok := c.mrs[key]; !ok {
		return fmt.Errorf("mock: MR %s!%d not found", projectPath, iid)
	}
	approvals := c.approvals[key]
	filtered := approvals[:0]
	for _, approval := range approvals {
		if approval.Username != c.username {
			filtered = append(filtered, approval)
		}
	}
	c.approvals[key] = filtered
	return nil
}

func (c *MockClient) CreateMR(_ context.Context, projectPath, sourceBranch, targetBranch, title, description string, draft bool) (*MR, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	iid := c.nextMRIID
	c.nextMRIID++
	mr := &MR{
		IID:            iid,
		Title:          title,
		Body:           description,
		HeadBranch:     sourceBranch,
		BaseBranch:     targetBranch,
		State:          mrStateOpen,
		Draft:          draft,
		AuthorUsername: c.username,
		ProjectPath:    projectPath,
		WebURL:         fmt.Sprintf("%s/%s/-/merge_requests/%d", c.host, projectPath, iid),
		URL:            fmt.Sprintf("%s/%s/-/merge_requests/%d", c.host, projectPath, iid),
		CreatedAt:      time.Now().UTC(),
		UpdatedAt:      time.Now().UTC(),
	}
	c.mrs[mockMRKey{Project: projectPath, IID: iid}] = mr
	return mr, nil
}

func (c *MockClient) ListProjectBranches(_ context.Context, projectPath string) ([]RepoBranch, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.branches[projectPath], nil
}

// SeedRepoFile registers repository file content the mock will serve from
// ListRepoTree and GetRepoFileContent.
func (c *MockClient) SeedRepoFile(projectPath, ref, path string, content []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.repoFiles[mockRepoFileKey{Project: projectPath, Ref: ref, Path: path}] = content
}

// ListRepoTree returns the seeded files directly under path. Like the real
// endpoint this is non-recursive, so a file nested deeper surfaces as its
// intermediate directory entry rather than as a blob.
func (c *MockClient) ListRepoTree(
	_ context.Context, projectPath, path, ref string,
) ([]RepoTreeEntry, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	prefix := ""
	if path != "" {
		prefix = strings.TrimSuffix(path, "/") + "/"
	}
	seen := make(map[string]bool)
	entries := make([]RepoTreeEntry, 0)
	for key := range c.repoFiles {
		if key.Project != projectPath || key.Ref != ref || !strings.HasPrefix(key.Path, prefix) {
			continue
		}
		rest := strings.TrimPrefix(key.Path, prefix)
		if rest == "" {
			continue
		}
		name, entryType := rest, TreeEntryTypeBlob
		if idx := strings.Index(rest, "/"); idx >= 0 {
			name, entryType = rest[:idx], TreeEntryTypeTree
		}
		if seen[name] {
			continue
		}
		seen[name] = true
		entries = append(entries, RepoTreeEntry{
			Name: name,
			Type: entryType,
			Path: prefix + name,
		})
	}
	// Map iteration is unordered; sort so seeded fixtures list deterministically.
	sort.Slice(entries, func(i, j int) bool { return entries[i].Path < entries[j].Path })
	return entries, nil
}

func (c *MockClient) GetRepoFileContent(
	_ context.Context, projectPath, path, ref string,
) ([]byte, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	content, ok := c.repoFiles[mockRepoFileKey{Project: projectPath, Ref: ref, Path: path}]
	if !ok {
		return nil, fmt.Errorf("mock: file %q not found in %s@%s", path, projectPath, ref)
	}
	return content, nil
}

func (c *MockClient) SearchMRs(context.Context, string, string) ([]*MR, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := []*MR{}
	for _, mr := range c.mrs {
		out = append(out, mr)
	}
	return out, nil
}

func (c *MockClient) SearchMRsPaged(ctx context.Context, filter, customQuery string, page, perPage int) (*MRSearchPage, error) {
	mrs, _ := c.SearchMRs(ctx, filter, customQuery)
	return &MRSearchPage{MRs: mrs, TotalCount: len(mrs), Page: page, PerPage: perPage}, nil
}

func (c *MockClient) GetIssueState(_ context.Context, projectPath string, iid int) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if i, ok := c.issues[mockIssueKey{Project: projectPath, IID: iid}]; ok {
		return i.State, nil
	}
	return "", fmt.Errorf("mock: issue %s#%d not found", projectPath, iid)
}

// MergeMR marks the seeded MR as merged.
func (c *MockClient) MergeMR(_ context.Context, projectPath string, iid int, _ bool, _ string) (*MR, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	mr, ok := c.mrs[mockMRKey{Project: projectPath, IID: iid}]
	if !ok {
		return nil, fmt.Errorf("mock: MR %s!%d not found", projectPath, iid)
	}
	if isDraftMR(mr.Draft, mr.DetailedMergeStatus) {
		return nil, ErrMRIsDraft
	}
	mr.State = gitlabStateMerged
	now := time.Now().UTC()
	mr.MergedAt = &now
	return mr, nil
}

// GetProjectMergeMethods returns a canned merge-methods response (merge + squash).
func (c *MockClient) GetProjectMergeMethods(context.Context, string) (*ProjectMergeMethods, error) {
	return &ProjectMergeMethods{Merge: true, AllowSquash: true}, nil
}

// GetProtectedBranch always reports the branch as unprotected in the mock.
func (c *MockClient) GetProtectedBranch(context.Context, string, string) (*ProtectedBranch, error) {
	return nil, nil
}

// mockRecentProjectLimit is the size of the mock's recent project list, the
// same 100 the real membership list is capped at.
const mockRecentProjectLimit = 100

// ListUserProjects returns the mock's recent project list: the 100 most
// recently active seeded projects, or the built-in kandev/sample project when
// nothing is seeded.
func (c *MockClient) ListUserProjects(context.Context) ([]Project, error) {
	projects := c.allProjects()
	if len(projects) > mockRecentProjectLimit {
		projects = projects[:mockRecentProjectLimit]
	}
	return projects, nil
}

// allProjects returns every seeded project in activity order, or the built-in
// project when none are seeded.
func (c *MockClient) allProjects() []Project {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.seededProjects) > 0 {
		return append([]Project(nil), c.seededProjects...)
	}
	return []Project{
		{ID: 1, PathWithNamespace: "kandev/sample", Namespace: "kandev", Path: "sample", Name: "sample", WebURL: strings.TrimRight(c.host, "/") + "/kandev/sample", HTTPURLToRepo: strings.TrimRight(c.host, "/") + "/kandev/sample.git", DefaultBranch: "main"},
	}
}

// SeedProjects makes projects available to the recent list and to search. The
// slice must be ordered most recently active first.
func (c *MockClient) SeedProjects(projects []Project) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.seededProjects = append(c.seededProjects, projects...)
}

func (c *MockClient) GetProjectByPath(ctx context.Context, projectPath string) (*Project, error) {
	projects := c.allProjects()
	for i := range projects {
		if projects[i].PathWithNamespace == projectPath {
			return &projects[i], nil
		}
	}
	return nil, nil
}

// SearchProjects returns the seeded projects whose path or name contains
// query, ignoring case. Search covers every seeded project, not only the recent
// list, and applies the same default and maximum limits as PATClient.
func (c *MockClient) SearchProjects(ctx context.Context, query string, limit int) ([]Project, error) {
	if limit <= 0 {
		limit = 20
	}
	if limit > projectSearchMaxLimit {
		limit = projectSearchMaxLimit
	}
	projects := c.allProjects()
	if query == "" {
		if len(projects) > limit {
			return projects[:limit], nil
		}
		return projects, nil
	}
	needle := strings.ToLower(query)
	out := make([]Project, 0, min(len(projects), limit))
	for _, p := range projects {
		if strings.Contains(strings.ToLower(p.PathWithNamespace), needle) ||
			strings.Contains(strings.ToLower(p.Name), needle) ||
			strings.Contains(strings.ToLower(p.Path), needle) {
			out = append(out, p)
			if len(out) == limit {
				break
			}
		}
	}
	return out, nil
}

func (c *MockClient) SetMRLabels(_ context.Context, projectPath string, iid int, labels []string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	mr, ok := c.mrs[mockMRKey{Project: projectPath, IID: iid}]
	if !ok {
		return fmt.Errorf("mock: MR %s!%d not found", projectPath, iid)
	}
	mr.Labels = append([]string(nil), labels...)
	return nil
}

func (c *MockClient) SetMRAssignees(_ context.Context, projectPath string, iid int, assigneeIDs []int) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	mr, ok := c.mrs[mockMRKey{Project: projectPath, IID: iid}]
	if !ok {
		return fmt.Errorf("mock: MR %s!%d not found", projectPath, iid)
	}
	assignees := make([]MRReviewer, 0, len(assigneeIDs))
	for _, assigneeID := range assigneeIDs {
		found := false
		for _, member := range c.members[projectPath] {
			if member.ID == int64(assigneeID) {
				assignees = append(assignees, MRReviewer{
					ID: member.ID, Username: member.Username, Name: member.Name, Type: "user",
				})
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("mock: project member %d not found", assigneeID)
		}
	}
	mr.Assignees = assignees
	return nil
}

func (c *MockClient) ListProjectMembers(_ context.Context, projectPath, query string) ([]ProjectMember, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	needle := strings.ToLower(strings.TrimSpace(query))
	members := make([]ProjectMember, 0, len(c.members[projectPath]))
	for _, member := range c.members[projectPath] {
		if needle != "" && !strings.Contains(strings.ToLower(member.Username), needle) &&
			!strings.Contains(strings.ToLower(member.Name), needle) {
			continue
		}
		members = append(members, member)
	}
	return members, nil
}

func (c *MockClient) SetMRReviewers(_ context.Context, projectPath string, iid int, reviewerIDs []int64) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	mr, ok := c.mrs[mockMRKey{Project: projectPath, IID: iid}]
	if !ok {
		return fmt.Errorf("mock: MR %s!%d not found", projectPath, iid)
	}
	reviewers := make([]MRReviewer, 0, len(reviewerIDs))
	for _, reviewerID := range reviewerIDs {
		found := false
		for _, member := range c.members[projectPath] {
			if member.ID == reviewerID {
				reviewers = append(reviewers, MRReviewer{ID: member.ID, Username: member.Username, Name: member.Name, Type: "user"})
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("mock: project member %d not found", reviewerID)
		}
	}
	mr.Reviewers = reviewers
	return nil
}

func (c *MockClient) GetMRSubscription(_ context.Context, projectPath string, iid int) (*SubscriptionState, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return &SubscriptionState{Subscribed: c.mrSubscriptions[mockMRKey{Project: projectPath, IID: iid}]}, nil
}

func (c *MockClient) SetMRSubscription(_ context.Context, projectPath string, iid int, subscribed bool) (*SubscriptionState, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.mrSubscriptions[mockMRKey{Project: projectPath, IID: iid}] = subscribed
	return &SubscriptionState{Subscribed: subscribed}, nil
}

func (c *MockClient) GetIssueSubscription(_ context.Context, projectPath string, iid int) (*SubscriptionState, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return &SubscriptionState{Subscribed: c.issueSubscriptions[mockIssueKey{Project: projectPath, IID: iid}]}, nil
}

func (c *MockClient) SetIssueSubscription(_ context.Context, projectPath string, iid int, subscribed bool) (*SubscriptionState, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.issueSubscriptions[mockIssueKey{Project: projectPath, IID: iid}] = subscribed
	return &SubscriptionState{Subscribed: subscribed}, nil
}

// Stats returns a summary of the seeded data, useful for E2E assertions.
func (c *MockClient) Stats() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return fmt.Sprintf(
		"mrs=%d discussions=%d issues=%d",
		len(c.mrs), totalDiscussions(c.discussions), len(c.issues),
	)
}

func totalDiscussions(m map[mockMRKey][]MRDiscussion) int {
	total := 0
	for _, d := range m {
		total += len(d)
	}
	return total
}
