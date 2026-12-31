// Package routingmigration converts legacy Office provider-routing settings
// into shared dynamic agent profiles. It reads the retained legacy tables once,
// never mutates them, and records a per-workspace marker so repeated boots are
// idempotent and never overwrite a profile the user has edited.
package routingmigration

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/runtime/routingpolicy"
	"github.com/kandev/kandev/internal/common/logger"
)

const migrationTableSQL = `
CREATE TABLE IF NOT EXISTS office_routing_migration (
	workspace_id TEXT PRIMARY KEY,
	status       TEXT NOT NULL,
	source_hash  TEXT NOT NULL,
	report_json  TEXT NOT NULL DEFAULT '{}',
	created_at   TIMESTAMP NOT NULL,
	updated_at   TIMESTAMP NOT NULL
)`

const (
	StatusMigrated = "migrated"
	StatusPartial  = "partial"
	StatusNoRoutes = "no_routes"
)

const (
	legacyNullJSON = "null"
	overrideSource = "override"
)

const (
	WarningUnresolvedMapping  = "legacy_provider_mapping_unresolved"
	WarningInvalidProfile     = "legacy_execution_profile_invalid"
	WarningWakeReasonPolicy   = "legacy_tier_per_reason_not_migrated"
	WarningInvalidAgentConfig = "legacy_agent_routing_invalid"
	WarningNoEligibleRoute    = "legacy_agent_routing_unrepresentable"
)

// Warning is one legacy setting that could not be represented losslessly.
// Warnings are persisted on the workspace migration report and logged at warn.
type Warning struct {
	Code        string `json:"code"`
	WorkspaceID string `json:"workspace_id"`
	AgentID     string `json:"agent_id,omitempty"`
	AgentName   string `json:"agent_name,omitempty"`
	ProviderID  string `json:"provider_id,omitempty"`
	Tier        string `json:"tier,omitempty"`
	Reason      string `json:"reason,omitempty"`
	Message     string `json:"message"`
}

// WorkspaceReport is the durable outcome for one workspace.
type WorkspaceReport struct {
	WorkspaceID       string    `json:"workspace_id"`
	Status            string    `json:"status"`
	CreatedProfileIDs []string  `json:"created_profile_ids,omitempty"`
	ReusedProfileIDs  []string  `json:"reused_profile_ids,omitempty"`
	BoundAgentIDs     []string  `json:"bound_agent_ids,omitempty"`
	Warnings          []Warning `json:"warnings,omitempty"`
}

// Result summarizes one migration pass.
type Result struct {
	Workspaces []WorkspaceReport `json:"workspaces"`
	Warnings   []Warning         `json:"warnings,omitempty"`
}

type legacyWorkspaceRow struct {
	WorkspaceID      string
	Enabled          bool
	DefaultTier      string
	ProviderOrderRaw string
	ProviderProfiles string
	TierPerReasonRaw string
	RoleTiersRaw     string
}

type legacyProviderProfile struct {
	TierMap             map[string]string `json:"tier_map"`
	ExecutionProfileIDs map[string]string `json:"execution_profile_ids"`
	TierProfileIDs      map[string]string `json:"tier_profile_ids"`
	Mode                string            `json:"mode"`
	Flags               []string          `json:"flags"`
	Env                 map[string]string `json:"env"`
}

type legacyAgentOverrides struct {
	ProviderOrderSource string            `json:"provider_order_source"`
	ProviderOrder       []string          `json:"provider_order"`
	TierSource          string            `json:"tier_source"`
	Tier                string            `json:"tier"`
	TierPerReasonSource string            `json:"tier_per_reason_source"`
	TierPerReason       map[string]string `json:"tier_per_reason"`
}

type candidateProfile struct {
	ID          string       `db:"id"`
	ParentName  string       `db:"parent_name"`
	Model       string       `db:"model"`
	Mode        string       `db:"mode"`
	Role        string       `db:"role"`
	WorkspaceID string       `db:"workspace_id"`
	DeletedAt   sql.NullTime `db:"deleted_at"`
	Enabled     bool         `db:"enabled"`
}

type agentIdentity struct {
	ID                      string
	Name                    string
	Role                    string
	Settings                string
	ExecutionAgentProfileID string
}

type routeCandidate struct {
	ProfileID  string
	ProviderID string
}

// Migrate runs the legacy-to-dynamic migration once for every workspace that
// still has an unmigrated legacy routing row. It returns the reports for the
// workspaces processed in this pass.
func Migrate(ctx context.Context, db *sqlx.DB, log *logger.Logger) (*Result, error) {
	if db == nil {
		return &Result{}, nil
	}
	if _, err := db.ExecContext(ctx, migrationTableSQL); err != nil {
		return nil, fmt.Errorf("office routing migration table: %w", err)
	}
	rows, err := db.QueryxContext(ctx, `SELECT workspace_id, enabled, default_tier, provider_order, provider_profiles,
		COALESCE(tier_per_reason, '{}'), COALESCE(role_tiers, '{}')
		FROM office_workspace_routing ORDER BY workspace_id`)
	if err != nil {
		return nil, fmt.Errorf("list legacy office workspace routing: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var legacyRows []legacyWorkspaceRow
	for rows.Next() {
		var row legacyWorkspaceRow
		var enabled int
		if err := rows.Scan(&row.WorkspaceID, &enabled, &row.DefaultTier, &row.ProviderOrderRaw,
			&row.ProviderProfiles, &row.TierPerReasonRaw, &row.RoleTiersRaw); err != nil {
			return nil, fmt.Errorf("scan legacy office workspace routing: %w", err)
		}
		row.Enabled = enabled != 0
		legacyRows = append(legacyRows, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	result := &Result{Workspaces: make([]WorkspaceReport, 0, len(legacyRows))}
	for _, row := range legacyRows {
		done, err := hasMigrationMarker(ctx, db, row.WorkspaceID)
		if err != nil {
			return nil, err
		}
		if done {
			continue
		}
		report, err := migrateWorkspace(ctx, db, row)
		if err != nil {
			return nil, fmt.Errorf("migrate office routing workspace %s: %w", row.WorkspaceID, err)
		}
		result.Workspaces = append(result.Workspaces, report)
		result.Warnings = append(result.Warnings, report.Warnings...)
		if log != nil && len(report.Warnings) > 0 {
			for _, warning := range report.Warnings {
				log.Warn("legacy office routing migration warning",
					zap.String("workspace_id", warning.WorkspaceID),
					zap.String("agent_id", warning.AgentID),
					zap.String("tier", warning.Tier),
					zap.String("provider_id", warning.ProviderID),
					zap.String("code", warning.Code),
					zap.String("message", warning.Message))
			}
		}
	}
	return result, nil
}

func hasMigrationMarker(ctx context.Context, db *sqlx.DB, workspaceID string) (bool, error) {
	var count int
	if err := db.GetContext(ctx, &count,
		db.Rebind(`SELECT COUNT(*) FROM office_routing_migration WHERE workspace_id = ?`), workspaceID); err != nil {
		return false, fmt.Errorf("read office routing migration marker: %w", err)
	}
	return count > 0, nil
}

type workspaceMigrator struct {
	ctx           context.Context
	tx            *sqlx.Tx
	row           legacyWorkspaceRow
	workspaceName string
	order         []string
	profiles      map[string]legacyProviderProfile
	roleTiers     map[string]string
	tierPerReason map[string]string
	created       []string
	reused        []string
	bound         []string
	warnings      []Warning
	routeCache    map[string]routeProfileResult
}

type routeProfileResult struct {
	profileID  string
	candidates []routeCandidate
}

func migrateWorkspace(ctx context.Context, db *sqlx.DB, row legacyWorkspaceRow) (WorkspaceReport, error) {
	tx, err := db.BeginTxx(ctx, nil)
	if err != nil {
		return WorkspaceReport{}, err
	}
	defer func() { _ = tx.Rollback() }()

	order, profiles, tierPerReason, roleTiers, err := decodeLegacyWorkspaceSettings(row)
	if err != nil {
		return WorkspaceReport{}, err
	}
	workspaceName, err := readWorkspaceName(ctx, tx, row.WorkspaceID)
	if err != nil {
		return WorkspaceReport{}, err
	}
	if err := ensureDynamicFamily(ctx, tx); err != nil {
		return WorkspaceReport{}, err
	}
	m := &workspaceMigrator{
		ctx: ctx, tx: tx, row: row, workspaceName: workspaceName,
		order: order, profiles: profiles, roleTiers: roleTiers, tierPerReason: tierPerReason,
		routeCache: map[string]routeProfileResult{},
	}
	m.recordWorkspaceWakeReasonWarnings()
	if err := m.ensureWorkspaceTierProfiles(); err != nil {
		return WorkspaceReport{}, err
	}
	if err := m.migrateAgents(); err != nil {
		return WorkspaceReport{}, err
	}
	report := m.report()
	if err := writeMigrationMarker(ctx, tx, row.WorkspaceID, report.Status, sourceHash(row), report); err != nil {
		return WorkspaceReport{}, err
	}
	if err := tx.Commit(); err != nil {
		return WorkspaceReport{}, err
	}
	return report, nil
}

func decodeLegacyWorkspaceSettings(row legacyWorkspaceRow) (
	[]string, map[string]legacyProviderProfile, map[string]string, map[string]string, error,
) {
	var order []string
	if err := json.Unmarshal([]byte(row.ProviderOrderRaw), &order); err != nil {
		return nil, nil, nil, nil, fmt.Errorf("decode provider_order: %w", err)
	}
	profiles := map[string]legacyProviderProfile{}
	if strings.TrimSpace(row.ProviderProfiles) != "" {
		if err := json.Unmarshal([]byte(row.ProviderProfiles), &profiles); err != nil {
			return nil, nil, nil, nil, fmt.Errorf("decode provider_profiles: %w", err)
		}
	}
	tierPerReason := map[string]string{}
	if err := decodeOptionalStringMap(row.TierPerReasonRaw, &tierPerReason); err != nil {
		return nil, nil, nil, nil, fmt.Errorf("decode tier_per_reason: %w", err)
	}
	roleTiers := map[string]string{}
	if err := decodeOptionalStringMap(row.RoleTiersRaw, &roleTiers); err != nil {
		return nil, nil, nil, nil, fmt.Errorf("decode role_tiers: %w", err)
	}
	return order, profiles, tierPerReason, roleTiers, nil
}

func decodeOptionalStringMap(raw string, target *map[string]string) error {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == legacyNullJSON {
		return nil
	}
	return json.Unmarshal([]byte(trimmed), target)
}

func readWorkspaceName(ctx context.Context, tx *sqlx.Tx, workspaceID string) (string, error) {
	var name string
	err := tx.GetContext(ctx, &name, tx.Rebind(`SELECT name FROM workspaces WHERE id = ?`), workspaceID)
	if errors.Is(err, sql.ErrNoRows) {
		return workspaceID, nil
	}
	if err != nil {
		return "", fmt.Errorf("read workspace name: %w", err)
	}
	if strings.TrimSpace(name) == "" {
		return workspaceID, nil
	}
	return strings.TrimSpace(name), nil
}

func (m *workspaceMigrator) report() WorkspaceReport {
	status := StatusMigrated
	if len(m.created) == 0 && len(m.reused) == 0 && len(m.bound) == 0 {
		status = StatusNoRoutes
	} else if len(m.warnings) > 0 {
		status = StatusPartial
	}
	return WorkspaceReport{
		WorkspaceID:       m.row.WorkspaceID,
		Status:            status,
		CreatedProfileIDs: append([]string(nil), m.created...),
		ReusedProfileIDs:  append([]string(nil), m.reused...),
		BoundAgentIDs:     append([]string(nil), m.bound...),
		Warnings:          append([]Warning(nil), m.warnings...),
	}
}

func ensureDynamicFamily(ctx context.Context, tx *sqlx.Tx) error {
	now := time.Now().UTC()
	_, err := tx.ExecContext(ctx, tx.Rebind(`
		INSERT INTO agents (id, name, supports_mcp, created_at, updated_at)
		VALUES (?, ?, 0, ?, ?)
		ON CONFLICT(id) DO NOTHING
	`), agents.DynamicAgentID, agents.DynamicAgentID, now, now)
	if err != nil {
		return fmt.Errorf("ensure dynamic agent family: %w", err)
	}
	return nil
}

func (m *workspaceMigrator) recordWorkspaceWakeReasonWarnings() {
	defaultTier := normalizeTier(m.row.DefaultTier)
	for _, reason := range sortedKeys(m.tierPerReason) {
		tier := normalizeTier(m.tierPerReason[reason])
		if tier == "" || tier == defaultTier {
			continue
		}
		m.warn(Warning{
			Code: WarningWakeReasonPolicy, WorkspaceID: m.row.WorkspaceID,
			Tier:    tier,
			Reason:  fmt.Sprintf("workspace wake reason %q selected tier %q", reason, tier),
			Message: "Office wake-reason tier policy cannot be represented by one static execution profile; set the Office agent's execution profile for that work explicitly",
		})
	}
}

func (m *workspaceMigrator) ensureWorkspaceTierProfiles() error {
	for _, tier := range []string{"frontier", "balanced", "economy"} {
		if _, _, err := m.ensureRouteProfile(tier, m.order, agentIdentity{}); err != nil {
			return err
		}
	}
	return nil
}

func (m *workspaceMigrator) migrateAgents() error {
	rows, err := m.tx.QueryxContext(m.ctx, m.tx.Rebind(`
		SELECT id, name, COALESCE(role, ''), COALESCE(settings, '{}'), COALESCE(execution_agent_profile_id, '')
		FROM agent_profiles
		WHERE workspace_id = ? AND role <> '' AND deleted_at IS NULL
		ORDER BY id
	`), m.row.WorkspaceID)
	if err != nil {
		return fmt.Errorf("list office agents: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var identities []agentIdentity
	for rows.Next() {
		var agent agentIdentity
		if err := rows.Scan(&agent.ID, &agent.Name, &agent.Role, &agent.Settings, &agent.ExecutionAgentProfileID); err != nil {
			return fmt.Errorf("scan office agent: %w", err)
		}
		identities = append(identities, agent)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, agent := range identities {
		if strings.TrimSpace(agent.ExecutionAgentProfileID) != "" {
			continue
		}
		overrides, err := decodeAgentOverrides(agent.Settings)
		if err != nil {
			m.warn(Warning{
				Code: WarningInvalidAgentConfig, WorkspaceID: m.row.WorkspaceID,
				AgentID: agent.ID, AgentName: agent.Name,
				Reason:  err.Error(),
				Message: "legacy agent routing settings could not be parsed; agent was not bound to a migrated profile",
			})
			continue
		}
		tier, order := m.effectiveRouteForAgent(agent, overrides)
		if len(order) == 0 {
			m.warn(Warning{
				Code: WarningNoEligibleRoute, WorkspaceID: m.row.WorkspaceID,
				AgentID: agent.ID, AgentName: agent.Name,
				Message: "legacy provider order is empty; agent was not bound to a migrated profile",
			})
			continue
		}
		profileID, candidates, err := m.ensureRouteProfile(tier, order, agent)
		if err != nil {
			return err
		}
		if len(candidates) == 0 || profileID == "" {
			m.warn(Warning{
				Code: WarningNoEligibleRoute, WorkspaceID: m.row.WorkspaceID,
				AgentID: agent.ID, AgentName: agent.Name, Tier: tier,
				Message: "no legacy provider mapping resolved to a launchable execution profile; agent was not bound to a migrated profile",
			})
			continue
		}
		m.recordAgentWakeReasonWarnings(agent, overrides, tier)
		now := time.Now().UTC()
		res, err := m.tx.ExecContext(m.ctx, m.tx.Rebind(`
			UPDATE agent_profiles
			SET execution_agent_profile_id = ?, agent_id = ?, updated_at = ?
			WHERE id = ? AND COALESCE(execution_agent_profile_id, '') = '' AND deleted_at IS NULL
		`), profileID, agents.DynamicAgentID, now, agent.ID)
		if err != nil {
			return fmt.Errorf("bind office agent %s: %w", agent.ID, err)
		}
		if n, _ := res.RowsAffected(); n > 0 {
			m.bound = append(m.bound, agent.ID)
		}
	}
	return nil
}

func (m *workspaceMigrator) effectiveRouteForAgent(agent agentIdentity, ov legacyAgentOverrides) (string, []string) {
	order := m.order
	if ov.ProviderOrderSource == overrideSource && len(ov.ProviderOrder) > 0 {
		order = append([]string(nil), ov.ProviderOrder...)
	}
	tier := normalizeTier(m.row.DefaultTier)
	if roleTier := normalizeTier(m.roleTiers[agent.Role]); roleTier != "" {
		tier = roleTier
	}
	if ov.TierSource == overrideSource {
		if overrideTier := normalizeTier(ov.Tier); overrideTier != "" {
			tier = overrideTier
		}
	}
	if tier == "" {
		tier = "balanced"
	}
	return tier, order
}

func (m *workspaceMigrator) recordAgentWakeReasonWarnings(agent agentIdentity, ov legacyAgentOverrides, baseTier string) {
	if ov.TierPerReasonSource != overrideSource {
		return
	}
	for _, reason := range sortedKeys(ov.TierPerReason) {
		tier := normalizeTier(ov.TierPerReason[reason])
		if tier == "" || tier == baseTier {
			continue
		}
		m.warn(Warning{
			Code: WarningWakeReasonPolicy, WorkspaceID: m.row.WorkspaceID,
			AgentID: agent.ID, AgentName: agent.Name, Tier: tier,
			Reason:  fmt.Sprintf("agent wake reason %q selected tier %q", reason, tier),
			Message: "legacy agent wake-reason tier override cannot be represented by one static execution profile; choose the agent's execution profile explicitly",
		})
	}
}

func (m *workspaceMigrator) ensureRouteProfile(tier string, order []string, agent agentIdentity) (string, []routeCandidate, error) {
	cacheKey := tier + "\x00" + strings.Join(order, "\x00")
	if existing, ok := m.routeCache[cacheKey]; ok {
		return existing.profileID, existing.candidates, nil
	}
	candidates, candidateWarnings, err := m.resolveTierCandidates(tier, order)
	if err != nil {
		return "", nil, err
	}
	m.warnings = append(m.warnings, candidateWarnings...)
	if len(candidates) == 0 {
		m.routeCache[cacheKey] = routeProfileResult{}
		return "", nil, nil
	}
	routeKey := "route:" + tier + ":" + strings.Join(providerIDs(candidates), ",")
	profileID := uuid.NewSHA1(uuid.NameSpaceURL, []byte("office-routing-migration/"+m.row.WorkspaceID+"/"+routeKey)).String()
	name := fmt.Sprintf("Office %s %s", m.workspaceName, titleTier(tier))
	if !sameOrder(order, m.order) {
		if strings.TrimSpace(agent.Name) != "" {
			name = fmt.Sprintf("Office %s %s %s", m.workspaceName, agent.Name, titleTier(tier))
		} else {
			name = fmt.Sprintf("Office %s %s (%s)", m.workspaceName, titleTier(tier), strings.Join(providerIDs(candidates), " -> "))
		}
	}
	exists, err := dynamicProfileExists(m.ctx, m.tx, profileID)
	if err != nil {
		return "", nil, err
	}
	if exists {
		m.reused = append(m.reused, profileID)
		m.routeCache[cacheKey] = routeProfileResult{profileID: profileID, candidates: candidates}
		return profileID, candidates, nil
	}
	created, err := createDynamicProfile(m.ctx, m.tx, profileID, name, candidates)
	if err != nil {
		return "", nil, err
	}
	if created {
		m.created = append(m.created, profileID)
	} else {
		m.reused = append(m.reused, profileID)
	}
	m.routeCache[cacheKey] = routeProfileResult{profileID: profileID, candidates: candidates}
	return profileID, candidates, nil
}

func (m *workspaceMigrator) resolveTierCandidates(tier string, order []string) ([]routeCandidate, []Warning, error) {
	var candidates []routeCandidate
	var warnings []Warning
	seen := map[string]bool{}
	if !m.row.Enabled && len(order) > 1 {
		// Legacy disabled routing resolved only the first configured provider;
		// do not bind agents to a later provider when the first mapping is
		// missing or invalid.
		order = order[:1]
	}
	for _, providerID := range order {
		providerID = strings.TrimSpace(providerID)
		if providerID == "" {
			continue
		}
		prof, ok := m.profiles[providerID]
		if !ok {
			warnings = append(warnings, Warning{
				Code: WarningUnresolvedMapping, WorkspaceID: m.row.WorkspaceID,
				ProviderID: providerID, Tier: tier,
				Message: "provider has no legacy profile mapping",
			})
			continue
		}
		profileID := strings.TrimSpace(prof.ExecutionProfileIDs[tier])
		if profileID == "" {
			profileID = strings.TrimSpace(prof.TierProfileIDs[tier])
		}
		if profileID == "" {
			model := strings.TrimSpace(prof.TierMap[tier])
			if model == "" {
				continue
			}
			matches, err := m.findLegacyModelProfiles(providerID, model, prof.Mode)
			if err != nil {
				return nil, warnings, err
			}
			if len(matches) != 1 {
				warnings = append(warnings, Warning{
					Code: WarningUnresolvedMapping, WorkspaceID: m.row.WorkspaceID,
					ProviderID: providerID, Tier: tier,
					Reason:  fmt.Sprintf("legacy model %q matched %d profiles", model, len(matches)),
					Message: "legacy model tier mapping must match exactly one active concrete execution profile",
				})
				continue
			}
			profileID = matches[0]
		}
		valid, reason, err := m.validateExecutionProfile(providerID, profileID)
		if err != nil {
			return nil, warnings, err
		}
		if !valid {
			warnings = append(warnings, Warning{
				Code: WarningInvalidProfile, WorkspaceID: m.row.WorkspaceID,
				ProviderID: providerID, Tier: tier, Reason: reason,
				Message: "legacy mapped execution profile is missing, invalid, or belongs to another provider",
			})
			continue
		}
		if seen[profileID] {
			continue
		}
		seen[profileID] = true
		candidates = append(candidates, routeCandidate{ProfileID: profileID, ProviderID: providerID})
	}
	return candidates, warnings, nil
}

func (m *workspaceMigrator) findLegacyModelProfiles(providerID, model, mode string) ([]string, error) {
	var rows []candidateProfile
	err := m.tx.SelectContext(m.ctx, &rows, m.tx.Rebind(`
		SELECT p.id, a.name AS parent_name, p.model, COALESCE(p.mode, '') AS mode, COALESCE(p.role, '') AS role,
			COALESCE(p.workspace_id, '') AS workspace_id, p.deleted_at, p.enabled
		FROM agent_profiles p JOIN agents a ON a.id = p.agent_id
		WHERE a.name = ? AND p.deleted_at IS NULL AND p.enabled = TRUE AND COALESCE(p.role, '') = ''
		ORDER BY p.id
	`), providerID)
	if err != nil {
		return nil, err
	}
	matches := make([]string, 0, 1)
	for _, profile := range rows {
		if profile.Model != model {
			continue
		}
		if mode != "" && profile.Mode != mode {
			continue
		}
		if profile.WorkspaceID != "" && profile.WorkspaceID != m.row.WorkspaceID {
			continue
		}
		if profile.ParentName == agents.DynamicAgentID {
			continue
		}
		matches = append(matches, profile.ID)
	}
	return matches, nil
}

func (m *workspaceMigrator) validateExecutionProfile(providerID, profileID string) (bool, string, error) {
	var profile candidateProfile
	err := m.tx.GetContext(m.ctx, &profile, m.tx.Rebind(`
		SELECT p.id, a.name AS parent_name, p.model, COALESCE(p.mode, '') AS mode, COALESCE(p.role, '') AS role,
			COALESCE(p.workspace_id, '') AS workspace_id, p.deleted_at, p.enabled
		FROM agent_profiles p JOIN agents a ON a.id = p.agent_id
		WHERE p.id = ?
	`), profileID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, "profile not found", nil
	}
	if err != nil {
		return false, "", err
	}
	if profile.DeletedAt.Valid || !profile.Enabled {
		return false, "profile is deleted or disabled", nil
	}
	if profile.Role != "" {
		return false, "profile is a rich Office identity", nil
	}
	if profile.ParentName == agents.DynamicAgentID {
		return false, "nested dynamic profiles are not candidates", nil
	}
	if profile.ParentName != providerID {
		return false, fmt.Sprintf("profile provider %q does not match %q", profile.ParentName, providerID), nil
	}
	if profile.WorkspaceID != "" && profile.WorkspaceID != m.row.WorkspaceID {
		return false, "profile belongs to another workspace", nil
	}
	if strings.TrimSpace(profile.Model) == "" {
		return false, "profile has no model configured", nil
	}
	return true, "", nil
}

func dynamicProfileExists(ctx context.Context, tx *sqlx.Tx, profileID string) (bool, error) {
	var count int
	if err := tx.GetContext(ctx, &count, tx.Rebind(`SELECT COUNT(*) FROM agent_profiles WHERE id = ?`), profileID); err != nil {
		return false, err
	}
	return count > 0, nil
}

func createDynamicProfile(ctx context.Context, tx *sqlx.Tx, profileID, name string, candidates []routeCandidate) (bool, error) {
	now := time.Now().UTC()
	res, err := tx.ExecContext(ctx, tx.Rebind(`
		INSERT INTO agent_profiles (
			id, agent_id, name, agent_display_name, model, enabled, user_modified,
			created_at, updated_at, workspace_id, role, settings, permissions, status
		) VALUES (?, ?, ?, 'Dynamic', '', 1, 1, ?, ?, '', '', '{}', '{}', 'idle')
		ON CONFLICT(id) DO NOTHING
	`), profileID, agents.DynamicAgentID, name, now, now)
	if err != nil {
		return false, fmt.Errorf("create migrated dynamic profile: %w", err)
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return false, nil
	}
	if _, err := tx.ExecContext(ctx, tx.Rebind(`
		INSERT INTO dynamic_agent_profiles (
			profile_id, version, midturn_failover_enabled, failed_route_auto_retry_enabled,
			failed_route_auto_retry_max, tiers_activation, created_at, updated_at
		) VALUES (?, 1, 0, 0, 1, 'legacy', ?, ?)
	`), profileID, now, now); err != nil {
		return false, fmt.Errorf("create migrated dynamic document: %w", err)
	}
	rules, err := json.Marshal(legacyPolicyDocument())
	if err != nil {
		return false, err
	}
	for position, candidate := range candidates {
		if _, err := tx.ExecContext(ctx, tx.Rebind(`
			INSERT INTO dynamic_agent_routes
				(dynamic_profile_id, position, execution_profile_id, enabled, rules_json)
			VALUES (?, ?, ?, 1, ?)
		`), profileID, position, candidate.ProfileID, string(rules)); err != nil {
			return false, fmt.Errorf("create migrated dynamic route: %w", err)
		}
	}
	return true, nil
}

func legacyPolicyDocument() routingpolicy.Document {
	document := routingpolicy.DefaultDocument()
	document.Transient = routingpolicy.Policy{
		Retry: routingpolicy.RetryPolicy{
			Enabled: true, MaxRetries: 3, InitialIntervalSeconds: 5,
		},
		WaitForReset: routingpolicy.ResetWaitPolicy{
			Enabled: true, MaxWaitSeconds: 60,
		},
		OnExhausted: routingpolicy.OutcomeSkip,
	}
	document.Hard = routingpolicy.DefaultPolicy()
	return document
}

func writeMigrationMarker(ctx context.Context, tx *sqlx.Tx, workspaceID, status, source string, report WorkspaceReport) error {
	payload, err := json.Marshal(report)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	_, err = tx.ExecContext(ctx, tx.Rebind(`
		INSERT INTO office_routing_migration
			(workspace_id, status, source_hash, report_json, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(workspace_id) DO UPDATE SET
			status = excluded.status, source_hash = excluded.source_hash,
			report_json = excluded.report_json, updated_at = excluded.updated_at
	`), workspaceID, status, source, string(payload), now, now)
	if err != nil {
		return fmt.Errorf("write office routing migration marker: %w", err)
	}
	return nil
}

func decodeAgentOverrides(settings string) (legacyAgentOverrides, error) {
	raw := map[string]json.RawMessage{}
	if strings.TrimSpace(settings) != "" {
		if err := json.Unmarshal([]byte(settings), &raw); err != nil {
			return legacyAgentOverrides{}, fmt.Errorf("parse settings: %w", err)
		}
	}
	entry, ok := raw["routing"]
	if !ok || len(entry) == 0 || string(entry) == legacyNullJSON {
		return legacyAgentOverrides{}, nil
	}
	var ov legacyAgentOverrides
	if err := json.Unmarshal(entry, &ov); err != nil {
		return legacyAgentOverrides{}, fmt.Errorf("parse routing overrides: %w", err)
	}
	return ov, nil
}

func sourceHash(row legacyWorkspaceRow) string {
	payload, _ := json.Marshal(row)
	sum := sha256.Sum256(payload)
	return fmt.Sprintf("%x", sum[:])
}

func normalizeTier(tier string) string {
	switch strings.ToLower(strings.TrimSpace(tier)) {
	case "frontier", "balanced", "economy":
		return strings.ToLower(strings.TrimSpace(tier))
	default:
		return ""
	}
}

func titleTier(tier string) string {
	switch tier {
	case "frontier":
		return "Frontier"
	case "economy":
		return "Economy"
	default:
		return "Balanced"
	}
}

func providerIDs(candidates []routeCandidate) []string {
	out := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		out = append(out, candidate.ProviderID)
	}
	return out
}

func sameOrder(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func (m *workspaceMigrator) warn(warning Warning) {
	m.warnings = append(m.warnings, warning)
}
