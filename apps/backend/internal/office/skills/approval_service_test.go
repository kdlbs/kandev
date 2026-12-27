package skills_test

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/kandev/kandev/internal/office/models"
	"github.com/kandev/kandev/internal/office/skills"
)

type fakeSkillGovernance struct {
	required bool
	err      error
}

func (f *fakeSkillGovernance) GetRequireApprovalForSkillChanges(
	_ context.Context, _ string,
) (bool, error) {
	return f.required, f.err
}

type fakeSkillApprovals struct {
	created []*models.Approval
	err     error
}

func (f *fakeSkillApprovals) CreateApprovalWithActivity(
	_ context.Context, approval *models.Approval,
) error {
	f.created = append(f.created, approval)
	return f.err
}

func TestCreateSkill_AgentWriteStaysPendingWhenApprovalRequired(t *testing.T) {
	svc := newTestSkillService(t)
	approvals := &fakeSkillApprovals{}
	svc.SetGovernanceSettings(&fakeSkillGovernance{required: true})
	svc.SetApprovalCreator(approvals)

	ctx := context.Background()
	skill := &models.Skill{
		WorkspaceID:             "ws-approval",
		Name:                    "Pending Skill",
		SourceType:              "inline",
		Content:                 "# pending",
		CreatedByAgentProfileID: "agent-1",
	}
	if err := svc.ValidateAndPrepareSkill(ctx, skill); err != nil {
		t.Fatalf("validate: %v", err)
	}
	if err := svc.CreateSkill(ctx, skill); err != nil {
		t.Fatalf("create: %v", err)
	}
	if skill.ApprovalState != models.SkillApprovalStatePending {
		t.Fatalf("approval state = %q, want pending", skill.ApprovalState)
	}
	if len(approvals.created) != 1 {
		t.Fatalf("approval rows = %d, want 1", len(approvals.created))
	}
	if approvals.created[0].RequestedByAgentProfileID != "agent-1" {
		t.Errorf("requester = %q, want agent-1", approvals.created[0].RequestedByAgentProfileID)
	}

	stored, err := svc.GetSkill(ctx, skill.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if stored.ApprovalState != models.SkillApprovalStatePending {
		t.Errorf("stored state = %q, want pending", stored.ApprovalState)
	}
}

func TestMaterializeSkills_SkipsPendingProposal(t *testing.T) {
	svc := newTestSkillService(t)
	svc.SetGovernanceSettings(&fakeSkillGovernance{required: true})
	svc.SetApprovalCreator(&fakeSkillApprovals{})

	ctx := context.Background()
	skill := &models.Skill{
		WorkspaceID:             "ws-materialize",
		Name:                    "Pending Materialize",
		SourceType:              "inline",
		Content:                 "# pending",
		CreatedByAgentProfileID: "agent-1",
	}
	if err := svc.ValidateAndPrepareSkill(ctx, skill); err != nil {
		t.Fatalf("validate: %v", err)
	}
	if err := svc.CreateSkill(ctx, skill); err != nil {
		t.Fatalf("create: %v", err)
	}
	dirs, err := svc.MaterializeSkills(ctx, []string{skill.ID}, t.TempDir())
	if err != nil {
		t.Fatalf("materialize: %v", err)
	}
	if len(dirs) != 0 {
		t.Fatalf("materialized %d pending skill(s), want none", len(dirs))
	}
}

func TestCreateSkill_HumanWritePublishesWhenApprovalRequired(t *testing.T) {
	svc := newTestSkillService(t)
	svc.SetGovernanceSettings(&fakeSkillGovernance{required: true})

	ctx := context.Background()
	skill := &models.Skill{
		WorkspaceID: "ws-human",
		Name:        "Human Skill",
		SourceType:  "inline",
	}
	if err := svc.ValidateAndPrepareSkill(ctx, skill); err != nil {
		t.Fatalf("validate: %v", err)
	}
	if err := svc.CreateSkill(ctx, skill); err != nil {
		t.Fatalf("create: %v", err)
	}
	if skill.ApprovalState != models.SkillApprovalStateApproved {
		t.Fatalf("approval state = %q, want approved", skill.ApprovalState)
	}
}

func TestUpdateSkillAsActor_PreservesApprovedVersionUntilDecision(t *testing.T) {
	svc := newTestSkillService(t)
	approvals := &fakeSkillApprovals{}
	svc.SetGovernanceSettings(&fakeSkillGovernance{required: true})
	svc.SetApprovalCreator(approvals)

	ctx := context.Background()
	current := &models.Skill{
		WorkspaceID: "ws-update",
		Name:        "Approved Skill",
		Slug:        "approved-skill",
		SourceType:  "inline",
		Content:     "# approved",
	}
	if err := svc.ValidateAndPrepareSkill(ctx, current); err != nil {
		t.Fatalf("validate: %v", err)
	}
	// Seed an approved human-authored row, then let an agent propose an edit.
	current.CreatedByAgentProfileID = ""
	if err := svc.CreateSkill(ctx, current); err != nil {
		t.Fatalf("create: %v", err)
	}

	proposed := *current
	proposed.Content = "# proposed"
	if err := svc.UpdateSkillAsActor(ctx, current, &proposed, "agent-editor"); err != nil {
		t.Fatalf("update as actor: %v", err)
	}
	if len(approvals.created) != 1 {
		t.Fatalf("approval rows = %d, want 1", len(approvals.created))
	}

	stored, err := svc.GetSkill(ctx, current.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if stored.Content != "# approved" {
		t.Errorf("stored content = %q, want the approved version", stored.Content)
	}
	if stored.ApprovalState != models.SkillApprovalStateApproved {
		t.Errorf("stored state = %q, want approved", stored.ApprovalState)
	}

	approval := approvals.created[0]
	approval.Status = models.ApprovalStatusApproved
	if err := svc.ApplySkillApproval(ctx, approval); err != nil {
		t.Fatalf("apply: %v", err)
	}
	updated, err := svc.GetSkill(ctx, current.ID)
	if err != nil {
		t.Fatalf("get updated: %v", err)
	}
	if updated.Content != "# proposed" {
		t.Errorf("stored content = %q, want proposed", updated.Content)
	}
	if updated.ApprovalState != models.SkillApprovalStateApproved {
		t.Errorf("stored state = %q, want approved", updated.ApprovalState)
	}
}

func TestImportFromSourceAsActor_UsesGatedCreationAndPersistsAuthor(t *testing.T) {
	svc := newTestSkillService(t)
	approvals := &fakeSkillApprovals{}
	svc.SetGovernanceSettings(&fakeSkillGovernance{required: true})
	svc.SetApprovalCreator(approvals)

	fetcher := &mockFetcher{responses: map[string]fetchResp{
		"https://raw.githubusercontent.com/acme/tools/main/skills/deploy/SKILL.md": {
			body:   []byte("---\nname: Deploy\ndescription: Deploy helper\n---\n# Deploy\n"),
			status: http.StatusOK,
		},
	}}
	result, err := svc.ImportFromSourceAsActor(
		context.Background(), "ws-import", "acme/tools/deploy", "agent-importer", fetcher,
	)
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if len(result.Skills) != 1 {
		t.Fatalf("skills = %d, want 1", len(result.Skills))
	}
	imported := result.Skills[0]
	if imported.ApprovalState != models.SkillApprovalStatePending {
		t.Errorf("approval state = %q, want pending", imported.ApprovalState)
	}
	if imported.CreatedByAgentProfileID != "agent-importer" {
		t.Errorf("author = %q, want agent-importer", imported.CreatedByAgentProfileID)
	}
	if len(approvals.created) != 1 {
		t.Fatalf("approvals = %d, want 1", len(approvals.created))
	}
}

func TestImportFromSourceAsActor_ApprovalFailureLeavesNoPublishedRow(t *testing.T) {
	svc := newTestSkillService(t)
	svc.SetGovernanceSettings(&fakeSkillGovernance{required: true})
	svc.SetApprovalCreator(&fakeSkillApprovals{err: errors.New("approval store down")})

	fetcher := &mockFetcher{responses: map[string]fetchResp{
		"https://raw.githubusercontent.com/acme/tools/main/skills/deploy/SKILL.md": {
			body: []byte("---\nname: Deploy\n---\n# Deploy\n"), status: http.StatusOK,
		},
	}}
	_, err := svc.ImportFromSourceAsActor(
		context.Background(), "ws-import-fail", "acme/tools/deploy", "agent-importer", fetcher,
	)
	if err == nil {
		t.Fatal("expected approval failure to fail the import")
	}
	if _, getErr := svc.GetSkillFromConfig(context.Background(), "kandev-deploy"); getErr == nil {
		t.Fatal("imported skill row survived a failed approval insert")
	}
}

func TestImportFromSourceAsActor_PersistsAuthorWithoutReview(t *testing.T) {
	svc := newTestSkillService(t)
	svc.SetGovernanceSettings(&fakeSkillGovernance{required: false})

	fetcher := &mockFetcher{responses: map[string]fetchResp{
		"https://raw.githubusercontent.com/acme/tools/main/skills/deploy/SKILL.md": {
			body: []byte("---\nname: Deploy\n---\n# Deploy\n"), status: http.StatusOK,
		},
	}}
	result, err := svc.ImportFromSourceAsActor(
		context.Background(), "ws-import-open", "acme/tools/deploy", "agent-importer", fetcher,
	)
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if got := result.Skills[0].CreatedByAgentProfileID; got != "agent-importer" {
		t.Errorf("author = %q, want agent-importer", got)
	}
	if got := result.Skills[0].ApprovalState; got != models.SkillApprovalStateApproved {
		t.Errorf("approval state = %q, want approved", got)
	}
}

func TestUpdateSkillAsActor_StaleDecisionDoesNotRevertHumanEdit(t *testing.T) {
	svc := newTestSkillService(t)
	approvals := &fakeSkillApprovals{}
	svc.SetGovernanceSettings(&fakeSkillGovernance{required: true})
	svc.SetApprovalCreator(approvals)
	ctx := context.Background()

	current := &models.Skill{
		WorkspaceID: "ws-stale", Name: "Original", Slug: "kandev-original",
		SourceType: "inline", Content: "# original",
	}
	if err := svc.ValidateAndPrepareSkill(ctx, current); err != nil {
		t.Fatalf("validate: %v", err)
	}
	if err := svc.CreateSkill(ctx, current); err != nil {
		t.Fatalf("create: %v", err)
	}
	proposed := *current
	proposed.Content = "# proposed"
	if err := svc.UpdateSkillAsActor(ctx, current, &proposed, "agent-editor"); err != nil {
		t.Fatalf("propose: %v", err)
	}

	human := *current
	human.Name = "Human Rename"
	if err := svc.UpdateSkill(ctx, &human); err != nil {
		t.Fatalf("human edit: %v", err)
	}
	approval := approvals.created[0]
	approval.Status = models.ApprovalStatusApproved
	if err := svc.ApplySkillApproval(ctx, approval); !errors.Is(err, skills.ErrSkillRevisionStale) {
		t.Fatalf("apply stale = %v, want ErrSkillRevisionStale", err)
	}
	stored, err := svc.GetSkill(ctx, current.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if stored.Name != "Human Rename" || stored.Content != "# original" {
		t.Errorf("stored = name %q content %q, want human edit preserved", stored.Name, stored.Content)
	}
}

func TestImportUserHomeSkillAsActor_UsesGatedCreationAndPreservesApprovedBase(t *testing.T) {
	svc := newTestSkillService(t)
	approvals := &fakeSkillApprovals{}
	svc.SetGovernanceSettings(&fakeSkillGovernance{required: true})
	svc.SetApprovalCreator(approvals)
	ctx := context.Background()
	home := t.TempDir()
	writeUserHomeSkill(t, home, ".codex/skills/review",
		"---\nname: Code Review\n---\n# Review\n", nil)
	svc.SetUserHomeResolver(func() (string, error) { return home, nil })
	svc.SetUserSkillDirResolver(func(provider string) (string, bool) {
		return ".codex/skills", provider == "codex-acp"
	})

	imported, err := svc.ImportUserHomeSkillAsActor(ctx, "ws-home", "codex-acp", "review", "agent-importer")
	if err != nil {
		t.Fatalf("import user home: %v", err)
	}
	if imported.ApprovalState != models.SkillApprovalStatePending {
		t.Errorf("state = %q, want pending", imported.ApprovalState)
	}
	if imported.CreatedByAgentProfileID != "agent-importer" {
		t.Errorf("author = %q, want agent-importer", imported.CreatedByAgentProfileID)
	}
	if len(approvals.created) != 1 {
		t.Fatalf("approvals = %d, want 1", len(approvals.created))
	}

	writeUserHomeSkill(t, home, ".codex/skills/review",
		"---\nname: Code Review Updated\n---\n# Review updated\n", nil)
	proposed, err := svc.ImportUserHomeSkillAsActor(ctx, "ws-home", "codex-acp", "review", "agent-importer")
	if err != nil {
		t.Fatalf("refresh user home: %v", err)
	}
	stored, err := svc.GetSkill(ctx, imported.ID)
	if err != nil {
		t.Fatalf("get stored: %v", err)
	}
	if stored.Name != "Code Review" {
		t.Errorf("stored name = %q, want approved base preserved", stored.Name)
	}
	if proposed.Name != "Code Review Updated" {
		t.Errorf("proposal name = %q, want updated snapshot", proposed.Name)
	}
	if len(approvals.created) != 2 {
		t.Fatalf("approvals = %d, want create and update proposals", len(approvals.created))
	}
}

func TestApplySkillApproval_RejectsApprovalFromAnotherWorkspace(t *testing.T) {
	svc := newTestSkillService(t)
	approvals := &fakeSkillApprovals{}
	svc.SetGovernanceSettings(&fakeSkillGovernance{required: true})
	svc.SetApprovalCreator(approvals)
	ctx := context.Background()
	skill := &models.Skill{
		WorkspaceID:             "ws-owner",
		Name:                    "Owned Skill",
		SourceType:              "inline",
		Content:                 "# owned",
		CreatedByAgentProfileID: "agent-1",
	}
	if err := svc.ValidateAndPrepareSkill(ctx, skill); err != nil {
		t.Fatalf("validate: %v", err)
	}
	if err := svc.CreateSkill(ctx, skill); err != nil {
		t.Fatalf("create: %v", err)
	}
	approval := approvals.created[0]
	approval.Status = models.ApprovalStatusApproved
	approval.WorkspaceID = "ws-attacker"
	if err := svc.ApplySkillApproval(ctx, approval); !errors.Is(err, skills.ErrSkillRevisionStale) {
		t.Fatalf("apply cross-workspace = %v, want ErrSkillRevisionStale", err)
	}
	stored, err := svc.GetSkill(ctx, skill.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if stored.ApprovalState != models.SkillApprovalStatePending {
		t.Fatalf("state = %q, want pending", stored.ApprovalState)
	}
}

func TestApplySkillApproval_RefreshProposalAppliesTwice(t *testing.T) {
	svc := newTestSkillService(t)
	approvals := &fakeSkillApprovals{}
	svc.SetGovernanceSettings(&fakeSkillGovernance{required: true})
	svc.SetApprovalCreator(approvals)
	ctx := context.Background()
	current := &models.Skill{
		WorkspaceID: "ws-refresh", Name: "Refresh", Slug: "kandev-refresh",
		SourceType: "inline", Content: "# base",
	}
	if err := svc.ValidateAndPrepareSkill(ctx, current); err != nil {
		t.Fatalf("validate: %v", err)
	}
	if err := svc.CreateSkill(ctx, current); err != nil {
		t.Fatalf("create: %v", err)
	}
	proposed := *current
	proposed.Content = "# refreshed"
	if err := svc.UpdateSkillAsActor(ctx, current, &proposed, "agent-refresh"); err != nil {
		t.Fatalf("propose: %v", err)
	}
	approval := approvals.created[len(approvals.created)-1]
	approval.Status = models.ApprovalStatusApproved
	if err := svc.ApplySkillApproval(ctx, approval); err != nil {
		t.Fatalf("first apply: %v", err)
	}
	if err := svc.ApplySkillApproval(ctx, approval); err != nil {
		t.Fatalf("repeated apply: %v", err)
	}
}
