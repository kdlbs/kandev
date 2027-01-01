package sqlite_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/kandev/kandev/internal/office/models"
	"github.com/kandev/kandev/internal/office/repository/sqlite"
	"github.com/kandev/kandev/internal/testutil"
)

func TestSkillSystemFlag(t *testing.T) {
	exerciseSkillSystemFlag(t, newTestRepo(t))
}

func TestPostgresSkillSystemFlag(t *testing.T) {
	db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	exerciseSkillSystemFlag(t, newAuthorProviderRepo(t, db))
}

// @covers AC-PLATFORM-POSTGRES-DOMAIN-STORE-PARITY-001.3, AC-PLATFORM-POSTGRES-DOMAIN-STORE-PARITY-001.7
func exerciseSkillSystemFlag(t *testing.T, repo *sqlite.Repository) {
	t.Helper()
	ctx := context.Background()
	system := &models.Skill{
		ID: "system-skill", WorkspaceID: "ws-1", Name: "System", Slug: "system",
		SourceType: "inline", Content: "original", Version: "v1", ContentHash: "hash-v1",
		ApprovalState: "approved", IsSystem: true, SystemVersion: "2026.12",
	}
	ordinary := &models.Skill{
		ID: "ordinary-skill", WorkspaceID: "ws-1", Name: "Ordinary", Slug: "ordinary",
		SourceType: "inline", Content: "ordinary", Version: "v1", ContentHash: "ordinary-v1",
		ApprovalState: "approved",
	}
	for _, skill := range []*models.Skill{system, ordinary} {
		if err := repo.CreateSkill(ctx, skill); err != nil {
			t.Fatalf("CreateSkill(%s): %v", skill.ID, err)
		}
	}
	assertSkillSystemFlags(t, repo)

	system.Content = "refreshed"
	system.Version = "v2"
	system.ContentHash = "hash-v2"
	if err := repo.UpdateSkill(ctx, system); err != nil {
		t.Fatalf("UpdateSkill: %v", err)
	}
	refreshed, err := repo.GetSkill(ctx, system.ID)
	if err != nil {
		t.Fatalf("GetSkill after refresh: %v", err)
	}
	if refreshed.Content != "refreshed" || refreshed.Version != "v2" || refreshed.ContentHash != "hash-v2" {
		t.Fatalf("refreshed skill = content %q, version %q, hash %q",
			refreshed.Content, refreshed.Version, refreshed.ContentHash)
	}
	assertSkillSystemFlags(t, repo)

	current, err := repo.GetSkill(ctx, system.ID)
	if err != nil {
		t.Fatalf("GetSkill before matching revision: %v", err)
	}
	proposal := *current
	proposal.Content = "guarded update"
	proposal.Version = "v3"
	proposal.ContentHash = "hash-v3"
	updated, err := repo.UpdateSkillIfRevision(ctx, &proposal, current)
	if err != nil || !updated {
		t.Fatalf("UpdateSkillIfRevision matching revision = %v, %v; want true, nil", updated, err)
	}
	updatedSkill, err := repo.GetSkill(ctx, system.ID)
	if err != nil {
		t.Fatalf("GetSkill after matching revision: %v", err)
	}
	if updatedSkill.Content != "guarded update" || updatedSkill.Version != "v3" || updatedSkill.ContentHash != "hash-v3" {
		t.Fatalf("matching revision content = %q, version %q, hash %q",
			updatedSkill.Content, updatedSkill.Version, updatedSkill.ContentHash)
	}
	assertSkillSystemFlags(t, repo)

	beforeMismatch, err := repo.GetSkill(ctx, system.ID)
	if err != nil {
		t.Fatalf("GetSkill before mismatched revision: %v", err)
	}
	mismatchedExpected := *beforeMismatch
	mismatchedExpected.IsSystem = !mismatchedExpected.IsSystem
	mismatchedProposal := *beforeMismatch
	mismatchedProposal.Content = "must not be applied"
	updated, err = repo.UpdateSkillIfRevision(ctx, &mismatchedProposal, &mismatchedExpected)
	if err != nil || updated {
		t.Fatalf("UpdateSkillIfRevision mismatched system flag = %v, %v; want false, nil", updated, err)
	}
	afterMismatch, err := repo.GetSkill(ctx, system.ID)
	if err != nil {
		t.Fatalf("GetSkill after mismatched revision: %v", err)
	}
	if !reflect.DeepEqual(afterMismatch, beforeMismatch) {
		t.Fatalf("mismatched revision changed stored skill: got %+v, want %+v", afterMismatch, beforeMismatch)
	}
	assertSkillSystemFlags(t, repo)
}

func assertSkillSystemFlags(t *testing.T, repo *sqlite.Repository) {
	t.Helper()
	ctx := context.Background()
	for _, want := range []struct {
		id       string
		isSystem bool
	}{
		{id: "system-skill", isSystem: true},
		{id: "ordinary-skill", isSystem: false},
	} {
		got, err := repo.GetSkill(ctx, want.id)
		if err != nil {
			t.Fatalf("GetSkill(%s): %v", want.id, err)
		}
		if got.ID != want.id || got.IsSystem != want.isSystem {
			t.Fatalf("GetSkill(%s) = id %q, is_system %v; want id %q, is_system %v",
				want.id, got.ID, got.IsSystem, want.id, want.isSystem)
		}
	}

	system, err := repo.ListSystemSkills(ctx, "ws-1")
	if err != nil {
		t.Fatalf("ListSystemSkills: %v", err)
	}
	if len(system) != 1 || system[0].ID != "system-skill" || !system[0].IsSystem {
		t.Fatalf("ListSystemSkills = %+v; want only the system skill", system)
	}
	ordinary, err := repo.ListNonSystemSkills(ctx, "ws-1")
	if err != nil {
		t.Fatalf("ListNonSystemSkills: %v", err)
	}
	if len(ordinary) != 1 || ordinary[0].ID != "ordinary-skill" || ordinary[0].IsSystem {
		t.Fatalf("ListNonSystemSkills = %+v; want only the ordinary skill", ordinary)
	}
}

func TestRunSkillSnapshotsRemainStableAfterSkillUpdate(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	skill := &models.Skill{
		ID:            "skill-1",
		WorkspaceID:   "ws-1",
		Name:          "Review",
		Slug:          "review",
		SourceType:    "inline",
		Content:       "original",
		Version:       "v1",
		ContentHash:   "hash-original",
		ApprovalState: "approved",
	}
	if err := repo.CreateSkill(ctx, skill); err != nil {
		t.Fatalf("CreateSkill: %v", err)
	}
	if err := repo.CreateRunSkillSnapshots(ctx, []models.RunSkillSnapshot{{
		RunID:            "run-1",
		SkillID:          skill.ID,
		DisplayName:      skill.Name,
		Slug:             skill.Slug,
		LabelSource:      "captured",
		Version:          skill.Version,
		ContentHash:      skill.ContentHash,
		MaterializedPath: "/tmp/run-1/skills/review",
	}}); err != nil {
		t.Fatalf("CreateRunSkillSnapshots: %v", err)
	}

	skill.Content = "updated"
	skill.Version = "v2"
	skill.ContentHash = "hash-updated"
	if err := repo.UpdateSkill(ctx, skill); err != nil {
		t.Fatalf("UpdateSkill: %v", err)
	}

	snapshots, err := repo.ListRunSkillSnapshots(ctx, "run-1")
	if err != nil {
		t.Fatalf("ListRunSkillSnapshots: %v", err)
	}
	if len(snapshots) != 1 {
		t.Fatalf("snapshots = %d, want 1", len(snapshots))
	}
	got := snapshots[0]
	if got.Version != "v1" || got.ContentHash != "hash-original" {
		t.Fatalf("snapshot changed after source update: %#v", got)
	}
	if got.DisplayName != "Review" || got.Slug != "review" || got.LabelSource != "captured" {
		t.Fatalf("snapshot label changed after source update: %#v", got)
	}
}

func TestRunSkillSnapshotLabelRetention(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	if err := repo.CreateRunSkillSnapshots(ctx, []models.RunSkillSnapshot{{
		RunID: "run-2", SkillID: "skill-2", DisplayName: "Legacy Review", Slug: "legacy-review",
		LabelSource: "captured", Version: "v1", ContentHash: "hash", MaterializedPath: "/tmp/skills",
	}}); err != nil {
		t.Fatalf("CreateRunSkillSnapshots: %v", err)
	}
	if err := repo.CreateRunSkillSnapshots(ctx, []models.RunSkillSnapshot{{
		RunID: "run-2", SkillID: "skill-2", DisplayName: "Renamed Review", Slug: "renamed-review",
		LabelSource: "captured", Version: "v2", ContentHash: "hash-2", MaterializedPath: "/tmp/skills-2",
	}}); err != nil {
		t.Fatalf("replace snapshot: %v", err)
	}
	snapshots, err := repo.ListRunSkillSnapshots(ctx, "run-2")
	if err != nil {
		t.Fatalf("ListRunSkillSnapshots: %v", err)
	}
	if len(snapshots) != 1 || snapshots[0].DisplayName != "Renamed Review" {
		t.Fatalf("snapshots = %#v, want one updated snapshot", snapshots)
	}
}
