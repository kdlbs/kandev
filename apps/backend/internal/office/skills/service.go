package skills

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"strings"
	"time"

	settingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/common/skillslug"
	"github.com/kandev/kandev/internal/office/models"
	"github.com/kandev/kandev/internal/office/shared"

	"go.uber.org/zap"
)

// skillRepo is the persistence interface required by SkillService.
// `ListSystemSkills` / `GetSkillBySlug` are needed by the lazy
// per-workspace system-skill sync that fires on each list/inject
// path (ensures fresh workspaces created after backend startup
// receive the bundled set on their first skills access).
type skillRepo interface {
	CreateSkill(ctx context.Context, skill *models.Skill) error
	GetSkill(ctx context.Context, id string) (*models.Skill, error)
	GetSkillBySlug(ctx context.Context, workspaceID, slug string) (*models.Skill, error)
	ListSkills(ctx context.Context, workspaceID string) ([]*models.Skill, error)
	ListSystemSkills(ctx context.Context, workspaceID string) ([]*models.Skill, error)
	ListNonSystemSkills(ctx context.Context, workspaceID string) ([]*models.Skill, error)
	NormalizeSkillSlug(ctx context.Context, workspaceID, skillID, oldSlug, newSlug string) (bool, error)
	UpdateSkill(ctx context.Context, skill *models.Skill) error
	UpdateSkillIfRevision(ctx context.Context, skill, expected *models.Skill) (bool, error)
	DeleteSkill(ctx context.Context, id string) error

	// Agent-profile access threaded through to SystemSyncRepo so the
	// lazy per-workspace sync can scrub deleted system-skill IDs out
	// of agent_profiles.skill_ids.
	ListAgentInstances(ctx context.Context, workspaceID string) ([]*settingsmodels.AgentProfile, error)
	UpdateAgentInstance(ctx context.Context, agent *settingsmodels.AgentProfile) error
}

// configLoader is the subset of configloader.ConfigLoader used by SkillService.
type configLoader interface {
	BasePath() string
}

// governanceSettings reads the workspace policy that gates agent-authored
// skill changes. A read error must fail the write closed.
type governanceSettings interface {
	GetRequireApprovalForSkillChanges(ctx context.Context, workspaceID string) (bool, error)
}

// approvalCreator records a pending skill proposal for human review.
type approvalCreator interface {
	CreateApprovalWithActivity(ctx context.Context, approval *models.Approval) error
}

// SkillService provides skill CRUD and related business logic.
type SkillService struct {
	repo                 skillRepo
	logger               *logger.Logger
	activity             shared.ActivityLogger
	agents               shared.AgentReader
	cfgLoader            configLoader
	userSkillDirResolver UserSkillDirResolver
	userHomeResolver     func() (string, error)
	governance           governanceSettings
	approvals            approvalCreator
}

// NewSkillService creates a new SkillService.
func NewSkillService(
	repo skillRepo,
	log *logger.Logger,
	activity shared.ActivityLogger,
	agents shared.AgentReader,
	cfgLoader configLoader,
) *SkillService {
	return &SkillService{
		repo:             repo,
		logger:           log.WithFields(zap.String("component", "office-skills")),
		activity:         activity,
		agents:           agents,
		cfgLoader:        cfgLoader,
		userHomeResolver: osUserHomeDir,
	}
}

// SetGovernanceSettings wires the workspace policy that gates agent-authored
// skill changes.
func (s *SkillService) SetGovernanceSettings(g governanceSettings) {
	s.governance = g
}

// SetApprovalCreator wires the approval store used for pending proposals.
func (s *SkillService) SetApprovalCreator(a approvalCreator) {
	s.approvals = a
}

// SkillSourceTypeInline is the default skill source type for content stored
// directly in the DB.
const SkillSourceTypeInline = "inline"

// SkillSourceTypeUserHome identifies provider skills imported from the user's
// home-directory agent skill stores as DB snapshots.
const SkillSourceTypeUserHome = "user_home"

var nonAlphanumRe = regexp.MustCompile(`[^a-z0-9]+`)

// GenerateSlug creates a kebab-case slug from a name.
func GenerateSlug(name string) string {
	lower := strings.ToLower(strings.TrimSpace(name))
	slug := nonAlphanumRe.ReplaceAllString(lower, "-")
	slug = strings.Trim(slug, "-")
	if slug == "" {
		return "skill"
	}
	return slug
}

// SkillWithUsage extends models.Skill with the number of agent instances using it.
type SkillWithUsage struct {
	models.Skill
	UsedByCount int `json:"used_by_count"`
}

// ListSkillsWithUsage returns all skills for a workspace with used-by-agent counts.
func (s *SkillService) ListSkillsWithUsage(ctx context.Context, wsID string) ([]*SkillWithUsage, error) {
	skills, err := s.ListSkillsFromConfig(ctx, wsID)
	if err != nil {
		return nil, err
	}
	counts := s.countSkillUsage(ctx)
	result := make([]*SkillWithUsage, len(skills))
	for i, sk := range skills {
		result[i] = &SkillWithUsage{Skill: *sk, UsedByCount: counts[sk.Slug]}
	}
	return result, nil
}

// countSkillUsage counts how many agents reference each skill slug.
func (s *SkillService) countSkillUsage(ctx context.Context) map[string]int {
	counts := make(map[string]int)
	if s.agents == nil {
		return counts
	}
	agents, err := s.agents.ListAgentInstances(ctx, "")
	if err != nil {
		return counts
	}
	for _, a := range agents {
		for _, slug := range ParseDesiredSlugs(a.DesiredSkills) {
			counts[slug]++
		}
	}
	return counts
}

// ValidateAndPrepareSkill validates and prepares a skill for creation.
// Call this before CreateSkill to auto-generate slug and validate uniqueness.
//
// Slug handling follows AC-001.11/AC-001.12: a caller-supplied slug must be
// well-formed or the request is rejected outright (no coercion); a
// well-formed slug is then normalized to its canonical (kandev-prefixed)
// form before the uniqueness check runs, so both the persisted slug and the
// duplicate check operate on the same canonical value.
func (s *SkillService) ValidateAndPrepareSkill(ctx context.Context, skill *models.Skill) error {
	if skill.Name == "" {
		return fmt.Errorf("skill name is required")
	}
	if skill.Slug == "" {
		skill.Slug = GenerateSlug(skill.Name)
	} else if !skillslug.WellFormed(skill.Slug) {
		return fmt.Errorf("invalid skill slug %q: must contain only letters, digits, underscore, and hyphen", skill.Slug)
	}
	skill.Slug = skillslug.Normalize(skill.Slug)
	if err := s.validateSlugUnique(ctx, skill.WorkspaceID, skill.Slug, ""); err != nil {
		return err
	}
	prepareSkillPackageMetadata(skill)
	return s.validateSourceType(string(skill.SourceType))
}

func prepareSkillPackageMetadata(skill *models.Skill) {
	if skill.Version == "" {
		skill.Version = "1"
	}
	if skill.ApprovalState == "" {
		skill.ApprovalState = "approved"
	}
	if skill.DefaultForRoles == "" {
		skill.DefaultForRoles = "[]"
	}
	skill.ContentHash = models.SkillPackageContentHash(
		skill.Content, skill.FileInventory, skill.SourceLocator,
	)
}

// ValidateSkillUpdate validates a skill update for slug uniqueness. Slug
// handling mirrors ValidateAndPrepareSkill: an empty slug is not
// well-formed and is rejected like any other not-well-formed slug when the
// caller supplies one; the caller omits the field entirely (slugRequested
// false) to leave the slug unchanged. A well-formed slug is normalized to
// canonical form before the uniqueness check runs.
//
// A request that never mentions slug must never fail on slug grounds. The
// config-import path can create a row with an empty stored slug outside
// this service's own validation, so an unrelated update to such a row
// heals it to a free name-derived slug rather than rejecting the caller's
// edit; if every candidate collides, the stored empty value is left as-is.
func (s *SkillService) ValidateSkillUpdate(ctx context.Context, skill *models.Skill, slugRequested bool) error {
	if !slugRequested && skill.Slug == "" {
		s.healEmptySlug(ctx, skill)
		return nil
	}
	if !skillslug.WellFormed(skill.Slug) {
		return fmt.Errorf("invalid skill slug %q: must contain only letters, digits, underscore, and hyphen", skill.Slug)
	}
	skill.Slug = skillslug.Normalize(skill.Slug)
	return s.validateSlugUnique(ctx, skill.WorkspaceID, skill.Slug, skill.ID)
}

// healEmptySlug assigns skill a name-derived slug when one is free in its
// workspace, and leaves its stored empty slug untouched otherwise.
func (s *SkillService) healEmptySlug(ctx context.Context, skill *models.Skill) {
	candidate := skillslug.Normalize(GenerateSlug(skill.Name))
	if s.validateSlugUnique(ctx, skill.WorkspaceID, candidate, skill.ID) == nil {
		skill.Slug = candidate
	}
}

func (s *SkillService) validateSlugUnique(ctx context.Context, workspaceID, slug, excludeID string) error {
	skills, err := s.repo.ListSkills(ctx, workspaceID)
	if err != nil {
		return fmt.Errorf("list skills for slug uniqueness check: %w", err)
	}
	for _, si := range skills {
		if si.Slug == slug && si.ID != excludeID {
			return fmt.Errorf("skill slug %q already exists in this workspace", slug)
		}
	}
	return nil
}

func (s *SkillService) validateSourceType(sourceType string) error {
	switch sourceType {
	case SkillSourceTypeInline, SkillSourceTypeUserHome, "local_path", "git", "skills_sh", "":
		return nil
	default:
		return fmt.Errorf("invalid source type: %q", sourceType)
	}
}

// requiresSkillApproval reports whether an agent-authored write must wait for
// a human decision. A failed policy read fails closed: the caller must not
// publish unapproved content.
func (s *SkillService) requiresSkillApproval(ctx context.Context, workspaceID, authorAgentID string) (bool, error) {
	if authorAgentID == "" || s.governance == nil {
		return false, nil
	}
	required, err := s.governance.GetRequireApprovalForSkillChanges(ctx, workspaceID)
	if err != nil {
		return false, fmt.Errorf("read skill approval policy: %w", err)
	}
	return required, nil
}

type skillApprovalPayload struct {
	Action      string        `json:"action"`
	SkillID     string        `json:"skill_id"`
	WorkspaceID string        `json:"workspace_id"`
	BaseSkill   *models.Skill `json:"base_skill,omitempty"`
	Skill       *models.Skill `json:"skill,omitempty"`
}

// ErrSkillRevisionStale means the reviewed skill changed before its decision
// was applied. The caller must not overwrite the newer revision. It reports
// that the proposed content was not published, so the approval claim can be
// released for an opposite decision.
type skillRevisionStaleError struct{}

func (skillRevisionStaleError) Error() string {
	return "skill revision changed since the proposal was reviewed"
}

func (skillRevisionStaleError) ApprovalEffectNotApplied() bool { return true }

var ErrSkillRevisionStale error = skillRevisionStaleError{}

func cloneSkill(skill *models.Skill) *models.Skill {
	if skill == nil {
		return nil
	}
	cp := *skill
	return &cp
}

// skillRevisionEqual compares every reviewed field. UpdatedAt is included so a
// human rename or description edit cannot be reverted by a stale proposal.
func skillRevisionEqual(a, b *models.Skill) bool {
	if a == nil || b == nil {
		return false
	}
	aa, bb := *a, *b
	if !sameSkillInstant(aa.CreatedAt, bb.CreatedAt) || !sameSkillInstant(aa.UpdatedAt, bb.UpdatedAt) {
		return false
	}
	aa.CreatedAt, bb.CreatedAt = time.Time{}, time.Time{}
	aa.UpdatedAt, bb.UpdatedAt = time.Time{}, time.Time{}
	return reflect.DeepEqual(aa, bb)
}

func sameSkillInstant(a, b time.Time) bool {
	return a.UTC().Truncate(time.Microsecond).Equal(b.UTC().Truncate(time.Microsecond))
}

func skillContentEqual(a, b *models.Skill) bool {
	if a == nil || b == nil {
		return false
	}
	aa, bb := *a, *b
	aa.CreatedAt = aa.CreatedAt.UTC().Truncate(time.Microsecond)
	bb.CreatedAt = bb.CreatedAt.UTC().Truncate(time.Microsecond)
	aa.UpdatedAt, bb.UpdatedAt = time.Time{}, time.Time{}
	aa.ApprovalState, bb.ApprovalState = "", ""
	return reflect.DeepEqual(aa, bb)
}

func (s *SkillService) createSkillApproval(
	ctx context.Context, action string, proposed *models.Skill,
) error {
	return s.createSkillApprovalFromBase(ctx, action, proposed, cloneSkill(proposed))
}

func (s *SkillService) createSkillApprovalFromBase(
	ctx context.Context, action string, proposed, base *models.Skill,
) error {
	if s.approvals == nil || proposed == nil {
		return nil
	}
	payload, err := json.Marshal(skillApprovalPayload{
		Action:      action,
		SkillID:     proposed.ID,
		WorkspaceID: proposed.WorkspaceID,
		BaseSkill:   base,
		Skill:       proposed,
	})
	if err != nil {
		return fmt.Errorf("marshal skill approval payload: %w", err)
	}
	approval := &models.Approval{
		WorkspaceID:               proposed.WorkspaceID,
		Type:                      models.ApprovalTypeSkillCreation,
		RequestedByAgentProfileID: proposed.CreatedByAgentProfileID,
		Payload:                   string(payload),
	}
	if err := s.approvals.CreateApprovalWithActivity(ctx, approval); err != nil {
		return fmt.Errorf("create skill approval: %w", err)
	}
	return nil
}

func (s *SkillService) createSkillApprovalFromCommitted(ctx context.Context, skillID string) error {
	committed, err := s.repo.GetSkill(ctx, skillID)
	if err != nil {
		return fmt.Errorf("reread pending skill: %w", err)
	}
	return s.createSkillApproval(ctx, "create", committed)
}

func (s *SkillService) discardPendingSkill(ctx context.Context, skillID string) {
	rollbackCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := s.repo.DeleteSkill(rollbackCtx, skillID); err != nil {
		s.logger.Warn("failed to roll back pending skill after approval write failed",
			zap.String("skill_id", skillID), zap.Error(err))
	}
}

// CreateSkill creates a new skill in the DB. When policy requires approval for
// the authoring agent, the row is stored pending and cannot be materialized
// until a human approves it.
func (s *SkillService) CreateSkill(ctx context.Context, skill *models.Skill) error {
	if skill.SourceType == "" {
		skill.SourceType = SkillSourceTypeInline
	}
	if skill.FileInventory == "" {
		skill.FileInventory = "[]"
	}
	prepareSkillPackageMetadata(skill)
	required, err := s.requiresSkillApproval(ctx, skill.WorkspaceID, skill.CreatedByAgentProfileID)
	if err != nil {
		return err
	}
	if required {
		if s.approvals == nil {
			return fmt.Errorf("skill approval store is not configured")
		}
		skill.ApprovalState = models.SkillApprovalStatePending
	}
	if err := s.repo.CreateSkill(ctx, skill); err != nil {
		return fmt.Errorf("create skill: %w", err)
	}
	if required {
		if err := s.createSkillApprovalFromCommitted(ctx, skill.ID); err != nil {
			s.discardPendingSkill(ctx, skill.ID)
			return err
		}
	}
	return nil
}

// UpdateSkillAsActor applies an update on behalf of an authenticated agent.
// When approval is required the persisted row is left untouched and the
// proposed snapshot is recorded for review; the returned skill describes the
// proposal (pending) rather than the still-approved stored version.
func (s *SkillService) UpdateSkillAsActor(
	ctx context.Context, current, proposed *models.Skill, actorAgentID string,
) error {
	required, err := s.requiresSkillApproval(ctx, proposed.WorkspaceID, actorAgentID)
	if err != nil {
		return err
	}
	if !required {
		return s.UpdateSkill(ctx, proposed)
	}
	proposed.CreatedByAgentProfileID = actorAgentID
	if proposed.ID == "" {
		proposed.ID = current.ID
	}
	if s.approvals == nil {
		return fmt.Errorf("skill approval store is not configured")
	}
	proposed.ApprovalState = models.SkillApprovalStatePending
	proposed.UpdatedAt = time.Now().UTC()
	prepareSkillPackageMetadata(proposed)
	proposed.ApprovalState = models.SkillApprovalStatePending
	return s.createSkillApprovalFromBase(ctx, "update", proposed, cloneSkill(current))
}

// ApplySkillApproval applies an approved proposal or closes a rejected new
// proposal. A rejected update leaves the previously approved row intact.
func (s *SkillService) ApplySkillApproval(ctx context.Context, approval *models.Approval) error {
	payload, err := decodeSkillApprovalPayload(approval)
	if err != nil {
		return err
	}
	target, skip, err := resolveSkillDecisionTarget(approval, payload)
	if err != nil || skip {
		return err
	}
	current, err := s.repo.GetSkill(ctx, payload.SkillID)
	if err != nil {
		return fmt.Errorf("get current skill: %w", err)
	}
	if current.WorkspaceID != payload.WorkspaceID {
		return fmt.Errorf("%w: skill moved to another workspace", ErrSkillRevisionStale)
	}
	if current.ApprovalState == target.ApprovalState && skillContentEqual(current, target) {
		return nil
	}
	if !skillRevisionEqual(current, payload.BaseSkill) {
		return fmt.Errorf("%w: current state is %q", ErrSkillRevisionStale, current.ApprovalState)
	}
	updated, err := s.repo.UpdateSkillIfRevision(ctx, target, payload.BaseSkill)
	if err != nil {
		return fmt.Errorf("apply skill revision: %w", err)
	}
	if updated {
		return nil
	}
	latest, getErr := s.repo.GetSkill(ctx, payload.SkillID)
	if getErr == nil && latest.ApprovalState == target.ApprovalState && skillContentEqual(latest, target) {
		return nil
	}
	return ErrSkillRevisionStale
}

func decodeSkillApprovalPayload(approval *models.Approval) (skillApprovalPayload, error) {
	var payload skillApprovalPayload
	if approval == nil || approval.Payload == "" {
		return payload, nil
	}
	if err := json.Unmarshal([]byte(approval.Payload), &payload); err != nil {
		return payload, fmt.Errorf("decode skill approval payload: %w", err)
	}
	return payload, nil
}

// resolveSkillDecisionTarget returns skip=true when the decision needs no
// persisted skill change (for example a rejected update).
func resolveSkillDecisionTarget(
	approval *models.Approval, payload skillApprovalPayload,
) (*models.Skill, bool, error) {
	if approval == nil || approval.Payload == "" || payload.SkillID == "" {
		return nil, true, nil
	}
	if err := validateSkillApprovalIdentity(approval, payload); err != nil {
		return nil, false, err
	}
	switch {
	case approval.Status == models.ApprovalStatusRejected && payload.Action == "create":
		return rejectedSkillCreateTarget(payload), false, nil
	case approval.Status == models.ApprovalStatusRejected:
		return nil, true, nil
	case approval.Status == models.ApprovalStatusApproved && payload.Action == "create":
		return approvedSkillCreateTarget(payload), false, nil
	case approval.Status == models.ApprovalStatusApproved:
		target, err := approvedSkillUpdateTarget(payload)
		return target, false, err
	default:
		return nil, true, nil
	}
}

func validateSkillApprovalIdentity(approval *models.Approval, payload skillApprovalPayload) error {
	if approval.WorkspaceID == "" || payload.WorkspaceID != approval.WorkspaceID {
		return fmt.Errorf("%w: approval workspace does not match its payload", ErrSkillRevisionStale)
	}
	if payload.BaseSkill == nil {
		return fmt.Errorf("%w: approval has no reviewed revision", ErrSkillRevisionStale)
	}
	if payload.BaseSkill.WorkspaceID != payload.WorkspaceID || payload.BaseSkill.ID != payload.SkillID {
		return fmt.Errorf("%w: approval identity does not match its reviewed skill", ErrSkillRevisionStale)
	}
	if payload.Skill == nil {
		return nil
	}
	if payload.Skill.WorkspaceID != approval.WorkspaceID || payload.Skill.ID != payload.SkillID {
		return fmt.Errorf("%w: proposed skill identity does not match its approval", ErrSkillRevisionStale)
	}
	return nil
}

func rejectedSkillCreateTarget(payload skillApprovalPayload) *models.Skill {
	target := cloneSkill(payload.BaseSkill)
	target.ApprovalState = models.SkillApprovalStateRejected
	return target
}

func approvedSkillCreateTarget(payload skillApprovalPayload) *models.Skill {
	target := cloneSkill(payload.BaseSkill)
	target.ApprovalState = models.SkillApprovalStateApproved
	return target
}

func approvedSkillUpdateTarget(payload skillApprovalPayload) (*models.Skill, error) {
	if payload.Skill == nil {
		return nil, fmt.Errorf("%w: approval has no proposed skill", ErrSkillRevisionStale)
	}
	target := cloneSkill(payload.Skill)
	prepareSkillPackageMetadata(target)
	target.ApprovalState = models.SkillApprovalStateApproved
	return target, nil
}

// GetSkill returns a skill by ID.
func (s *SkillService) GetSkill(ctx context.Context, id string) (*models.Skill, error) {
	return s.GetSkillFromConfig(ctx, id)
}

// ListSkills returns all skills for a workspace.
func (s *SkillService) ListSkills(ctx context.Context, wsID string) ([]*models.Skill, error) {
	return s.ListSkillsFromConfig(ctx, wsID)
}

// UpdateSkill updates a skill in the DB.
func (s *SkillService) UpdateSkill(ctx context.Context, skill *models.Skill) error {
	prepareSkillPackageMetadata(skill)
	if err := s.repo.UpdateSkill(ctx, skill); err != nil {
		return fmt.Errorf("update skill: %w", err)
	}
	return nil
}

// DeleteSkill deletes a skill from the DB.
func (s *SkillService) DeleteSkill(ctx context.Context, id string) error {
	skill, err := s.GetSkillFromConfig(ctx, id)
	if err != nil {
		return err
	}
	if err := s.repo.DeleteSkill(ctx, skill.ID); err != nil {
		return fmt.Errorf("delete skill: %w", err)
	}
	return nil
}

// GetSkillFromConfig looks up a skill by ID or slug.
func (s *SkillService) GetSkillFromConfig(ctx context.Context, idOrSlug string) (*models.Skill, error) {
	if skill, err := s.repo.GetSkill(ctx, idOrSlug); err == nil {
		return skill, nil
	}
	skills, err := s.repo.ListSkills(ctx, "")
	if err != nil {
		return nil, err
	}
	for _, sk := range skills {
		if sk.Slug == idOrSlug {
			return sk, nil
		}
	}
	return nil, fmt.Errorf("%w: %s", ErrSkillNotFound, idOrSlug)
}

// ListSkillsFromConfig returns all skills for a workspace.
// An empty workspaceID returns rows across all workspaces.
//
// Lazy system-skill sync: before reading the list, ensure the
// bundled system skills are present for `workspaceID`. Covers
// workspaces created after backend startup (e.g. via the onboarding
// wizard) — the startup sync only sees workspaces that existed when
// the backend booted. Idempotent; cheap when the system rows are
// already current.
func (s *SkillService) ListSkillsFromConfig(ctx context.Context, workspaceID string) ([]*models.Skill, error) {
	if workspaceID != "" {
		s.ensureSystemSkillsForWorkspace(ctx, workspaceID)
	}
	return s.repo.ListSkills(ctx, workspaceID)
}

// ensureSystemSkillsForWorkspace is the lazy per-workspace counterpart
// of SyncSystemSkills. Errors are logged and swallowed: a missed sync
// shows up as an empty System group in the UI, not a 500 from the
// list endpoint.
func (s *SkillService) ensureSystemSkillsForWorkspace(ctx context.Context, workspaceID string) {
	report, err := SyncSystemSkills(ctx, s.repo, []string{workspaceID}, nil, s.logger)
	if err != nil {
		s.logger.Warn("ensure system skills for workspace failed",
			zap.String("workspace_id", workspaceID), zap.Error(err))
		return
	}
	if len(report.Inserted) == 0 && len(report.Removed) == 0 {
		return
	}
	if backfiller, ok := s.agents.(interface {
		BackfillDefaultSkillsForWorkspace(context.Context, string)
	}); ok {
		backfiller.BackfillDefaultSkillsForWorkspace(ctx, workspaceID)
	}
}
