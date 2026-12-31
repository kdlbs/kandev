package cleanup

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/system/database"
	"github.com/kandev/kandev/internal/task/models"
)

// Scope identifies which task cohort a cleanup selection may touch.
type Scope string

const (
	ScopeFinishedOrArchived Scope = "finished_or_archived"
	ScopeInactive           Scope = "inactive"
)

// Cleanup categories.
const (
	CategoryToolPayloads       = "tool_payloads"
	CategoryHistoricalDiffs    = "historical_diffs"
	CategoryCleanupJobs        = "cleanup_jobs"
	CategoryPlanRevisions      = "plan_revisions"
	CategoryDuplicateSnapshots = "duplicate_snapshots"
	CategoryOrphanPayloads     = "orphan_payloads"
	CategoryDeliveryData       = "delivery_data"
)

const (
	GroupStandard = "standard"
	GroupAdvanced = "advanced"
)

type categoryDefinition struct {
	ID    string
	Group string
}

var categoryOrder = []categoryDefinition{
	{ID: CategoryToolPayloads, Group: GroupStandard},
	{ID: CategoryHistoricalDiffs, Group: GroupStandard},
	{ID: CategoryCleanupJobs, Group: GroupStandard},
	{ID: CategoryPlanRevisions, Group: GroupAdvanced},
	{ID: CategoryDuplicateSnapshots, Group: GroupAdvanced},
	{ID: CategoryOrphanPayloads, Group: GroupAdvanced},
	{ID: CategoryDeliveryData, Group: GroupAdvanced},
}

var categoryGroups = func() map[string]string {
	out := make(map[string]string, len(categoryOrder))
	for _, category := range categoryOrder {
		out[category.ID] = category.Group
	}
	return out
}()

// Age is a retention window. New selections use UTC days; weeks and months are
// kept for compatibility with existing approvals.
type Age struct {
	Value int    `json:"value"`
	Unit  string `json:"unit"`
}

const (
	AgeUnitDays   = "days"
	AgeUnitWeeks  = "weeks"
	AgeUnitMonths = "months"
)

func (a Age) Validate() error {
	limit := 0
	switch a.Unit {
	case AgeUnitDays:
		limit = 3650
	case AgeUnitWeeks:
		limit = 520
	case AgeUnitMonths:
		limit = 120
	default:
		return errors.New("invalid_age")
	}
	if a.Value < 1 || a.Value > limit {
		return errors.New("invalid_age")
	}
	return nil
}

func (a Age) Cutoff(now time.Time) time.Time {
	utc := now.UTC()
	switch a.Unit {
	case AgeUnitDays:
		return utc.AddDate(0, 0, -a.Value)
	case AgeUnitWeeks:
		return utc.AddDate(0, 0, -7*a.Value)
	default:
		month := time.Date(utc.Year(), utc.Month(), 1, utc.Hour(), utc.Minute(), utc.Second(), utc.Nanosecond(), time.UTC).AddDate(0, -a.Value, 0)
		day := min(utc.Day(), month.AddDate(0, 1, -1).Day())
		return month.AddDate(0, 0, day-1)
	}
}

// CategorySelection is one requested category and optional age override.
type CategorySelection struct {
	ID      string `json:"id"`
	Enabled bool   `json:"enabled"`
	Age     *Age   `json:"age,omitempty"`
}

// Selection is the user's cleanup selection.
type Selection struct {
	Scope      Scope               `json:"scope,omitempty"`
	Age        Age                 `json:"age"`
	Categories []CategorySelection `json:"categories"`
}

// ResolvedCategory is one validated category with its frozen cutoff.
type ResolvedCategory struct {
	ID      string    `json:"id"`
	Enabled bool      `json:"enabled"`
	Age     Age       `json:"age"`
	Cutoff  time.Time `json:"cutoff"`
}

// NormalizedSelection is the canonical selection bound to a preview identity.
// RuleSetVersion records the tool payload removal rule set approved for it.
type NormalizedSelection struct {
	Scope          Scope              `json:"scope"`
	Age            Age                `json:"age"`
	Categories     []ResolvedCategory `json:"categories"`
	Digest         string             `json:"digest,omitempty"`
	RuleSetVersion int                `json:"rule_set_version,omitempty"`
}

func NormalizeSelection(selection Selection, now time.Time) (NormalizedSelection, error) {
	return normalizeSelection(selection, now, int(models.CurrentToolPayloadRuleSet))
}

func normalizeSelection(selection Selection, now time.Time, ruleSetVersion int) (NormalizedSelection, error) {
	scope, err := normalizeSelectionScope(selection.Scope)
	if err != nil {
		return NormalizedSelection{}, err
	}
	if err := selection.Age.Validate(); err != nil {
		return NormalizedSelection{}, err
	}
	if len(selection.Categories) == 0 {
		return NormalizedSelection{}, errors.New("invalid_selection")
	}
	byID, err := indexSelectionCategories(selection.Categories)
	if err != nil {
		return NormalizedSelection{}, err
	}
	out, enabled := resolveSelectionCategories(byID, scope, selection.Age, now)
	if enabled == 0 {
		return NormalizedSelection{}, errors.New("invalid_selection")
	}
	out.RuleSetVersion = int(models.NormalizeToolPayloadRuleSet(ruleSetVersion))
	out.Digest = selectionDigest(out)
	return out, nil
}

func normalizeSelectionScope(scope Scope) (Scope, error) {
	if scope == "" {
		scope = ScopeFinishedOrArchived
	}
	if scope != ScopeFinishedOrArchived && scope != ScopeInactive {
		return "", errors.New("invalid_scope")
	}
	return scope, nil
}

func indexSelectionCategories(categories []CategorySelection) (map[string]CategorySelection, error) {
	byID := make(map[string]CategorySelection, len(categories))
	for _, category := range categories {
		if _, known := categoryGroups[category.ID]; !known {
			return nil, errors.New("invalid_selection")
		}
		if _, duplicate := byID[category.ID]; duplicate {
			return nil, errors.New("invalid_selection")
		}
		if category.Age != nil {
			if err := category.Age.Validate(); err != nil {
				return nil, err
			}
		}
		byID[category.ID] = category
	}
	return byID, nil
}

func resolveSelectionCategories(
	byID map[string]CategorySelection,
	scope Scope,
	age Age,
	now time.Time,
) (NormalizedSelection, int) {
	enabled := 0
	out := NormalizedSelection{Scope: scope, Age: age}
	for _, definition := range categoryOrder {
		category, present := byID[definition.ID]
		if !present {
			continue
		}
		selectedAge := age
		if category.Age != nil {
			selectedAge = *category.Age
		}
		if category.Enabled {
			enabled++
		}
		out.Categories = append(out.Categories, ResolvedCategory{
			ID: category.ID, Enabled: category.Enabled, Age: selectedAge, Cutoff: selectedAge.Cutoff(now),
		})
	}
	return out, enabled
}

func selectionDigest(selection NormalizedSelection) string {
	payload, _ := json.Marshal(struct {
		Scope          Scope              `json:"scope"`
		Age            Age                `json:"age"`
		Categories     []ResolvedCategory `json:"categories"`
		RuleSetVersion int                `json:"rule_set_version"`
	}{
		Scope: selection.Scope, Age: selection.Age,
		Categories: selection.Categories, RuleSetVersion: selection.RuleSetVersion,
	})
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:])
}

func isCurrentToolPayloadRuleSet(version int) bool {
	return models.NormalizeToolPayloadRuleSet(version) == models.CurrentToolPayloadRuleSet
}

// AllCategoryCapabilities returns the canonical category catalogue with every
// category initially available. Adapters demote unsupported categories.
func AllCategoryCapabilities() []CategoryCapability {
	out := make([]CategoryCapability, 0, len(categoryOrder))
	for _, definition := range categoryOrder {
		out = append(out, CategoryCapability{ID: definition.ID, Group: definition.Group, Available: true})
	}
	return out
}

// CategoryCapability reports whether a category can be measured on this build.
type CategoryCapability struct {
	ID        string `json:"id"`
	Group     string `json:"group"`
	Available bool   `json:"available"`
	Reason    string `json:"reason,omitempty"`
}

// Cursor is the persisted keyset position of an analysis pass.
type Cursor struct {
	Category     string `json:"category,omitempty"`
	TaskAfter    string `json:"task_after,omitempty"`
	TaskID       string `json:"task_id,omitempty"`
	SessionAfter string `json:"session_after,omitempty"`
	SessionID    string `json:"session_id,omitempty"`
	KeyAfter     string `json:"key_after,omitempty"`
	MessageRow   int64  `json:"message_row,omitempty"`
}

// UpperBounds freezes the scan's upper identity bounds at analysis start.
type UpperBounds struct {
	SchemaVersion         int    `json:"schema_version,omitempty"`
	UpperTask             string `json:"upper_task,omitempty"`
	UpperMessageRow       int64  `json:"upper_message_row,omitempty"`
	UpperMessageID        string `json:"upper_message_id,omitempty"`
	UpperJob              string `json:"upper_job,omitempty"`
	UpperHistoryTask      string `json:"upper_history_task,omitempty"`
	UpperHistoryChangeSet string `json:"upper_history_change_set,omitempty"`
	UpperPlanTask         string `json:"upper_plan_task,omitempty"`
	UpperSnapshotID       string `json:"upper_snapshot_id,omitempty"`
	UpperPayloadDigest    string `json:"upper_payload_digest,omitempty"`
	Generation            uint64 `json:"generation,omitempty"`
}

type PageLimits struct {
	MaxRows  int   `json:"max_rows"`
	MaxBytes int64 `json:"max_bytes"`
}

// CandidateItem is one immutable, approved-eligible cleanup identity.
type CandidateItem struct {
	Category       string `json:"category"`
	Key            string `json:"key"`
	TaskID         string `json:"task_id,omitempty"`
	Owner          string `json:"owner"`
	Version        string `json:"version,omitempty"`
	Bytes          int64  `json:"bytes,omitempty"`
	AllocatedBytes int64  `json:"allocated_bytes,omitempty"`
	ExternalBytes  int64  `json:"external_bytes,omitempty"`
	RefOID         string `json:"ref_oid,omitempty"`
}

// CandidatePage is one bounded scan page returned by the live adapter.
type CandidatePage struct {
	Items                 []CandidateItem   `json:"items"`
	Next                  Cursor            `json:"next"`
	Done                  bool              `json:"done"`
	Upper                 UpperBounds       `json:"upper,omitempty"`
	Partial               bool              `json:"partial,omitempty"`
	LimitReached          bool              `json:"limit_reached,omitempty"`
	Skipped               map[string]int64  `json:"skipped,omitempty"`
	UnavailableCategories map[string]string `json:"unavailable_categories,omitempty"`
}

// ApprovedPage is the exact manifest page presented for mutation.
type ApprovedPage struct {
	PreviewID       string          `json:"preview_id"`
	ManifestDigest  string          `json:"manifest_digest"`
	PageIndex       int             `json:"page_index"`
	PageDigest      string          `json:"page_digest"`
	Category        string          `json:"category"`
	SelectionDigest string          `json:"selection_digest"`
	Scope           Scope           `json:"scope,omitempty"`
	Cutoff          time.Time       `json:"cutoff,omitempty"`
	Generation      uint64          `json:"generation"`
	Now             time.Time       `json:"now,omitempty"`
	RunID           string          `json:"run_id,omitempty"`
	RuleSetVersion  int             `json:"rule_set_version,omitempty"`
	Items           []CandidateItem `json:"items"`
}

// ApplyResult reports bounded owner mutations for one approved page.
type ApplyResult struct {
	Applied           int              `json:"applied"`
	Bytes             int64            `json:"bytes"`
	Skipped           map[string]int64 `json:"skipped,omitempty"`
	ChangedMessageIDs []string         `json:"changed_message_ids,omitempty"`
	HistoryCleanup    bool             `json:"history_cleanup,omitempty"`
}

// CleanupCandidates is the narrow owner boundary used by the coordinator.
type CleanupCandidates interface {
	PreviewPage(ctx context.Context, selection NormalizedSelection, cursor Cursor, upper UpperBounds, limits PageLimits) (CandidatePage, error)
	ApplyPage(ctx context.Context, tx *sqlx.Tx, approved ApprovedPage) (ApplyResult, error)
}

// BackupResult records the verified backup stage of a one-time run.
type BackupResult struct {
	Choice      string     `json:"choice"`
	State       string     `json:"state"`
	Verified    bool       `json:"verified"`
	SizeBytes   int64      `json:"size_bytes,omitempty"`
	CompletedAt *time.Time `json:"completed_at,omitempty"`
	Error       string     `json:"error,omitempty"`
	// UnavailableTurns counts old diffs already missing when the backup ran.
	UnavailableTurns int `json:"unavailable_turns,omitempty"`
}

// ShrinkResult records optional database file reclamation independently of
// detail cleanup.
type ShrinkResult struct {
	State          string     `json:"state"`
	Requested      bool       `json:"requested"`
	StartedAt      *time.Time `json:"started_at,omitempty"`
	FinishedAt     *time.Time `json:"finished_at,omitempty"`
	SizeBefore     *int64     `json:"size_before,omitempty"`
	SizeAfter      *int64     `json:"size_after,omitempty"`
	WALBefore      *int64     `json:"wal_before,omitempty"`
	WALAfter       *int64     `json:"wal_after,omitempty"`
	ReclaimedBytes *int64     `json:"reclaimed_bytes,omitempty"`
	FreeBefore     *int64     `json:"free_before,omitempty"`
	FreeAfter      *int64     `json:"free_after,omitempty"`
	Error          string     `json:"error,omitempty"`
}

// CleanupResult reports the committed detail-removal stage.
type CleanupResult struct {
	State          string           `json:"state"`
	AppliedRows    int64            `json:"applied_rows"`
	RemovedBytes   int64            `json:"removed_bytes"`
	PagesCommitted int              `json:"pages_committed"`
	Skipped        map[string]int64 `json:"skipped,omitempty"`
	Error          string           `json:"error,omitempty"`
}

// RangeMeasurement is one measured size at a named point of the run.
type RangeMeasurement struct {
	Before *int64 `json:"before,omitempty"`
	After  *int64 `json:"after,omitempty"`
}

// RunMeasurements reports actual measured volume changes separately so a new
// backup is never hidden inside a database-size claim.
type RunMeasurements struct {
	Database      RangeMeasurement `json:"database"`
	WAL           RangeMeasurement `json:"wal"`
	Backups       RangeMeasurement `json:"backups"`
	Recovery      RangeMeasurement `json:"recovery"`
	DiskFree      RangeMeasurement `json:"disk_free"`
	DatabaseDelta *int64           `json:"database_delta,omitempty"`
	NetDiskDelta  *int64           `json:"net_disk_delta,omitempty"`
	Available     bool             `json:"available"`
	Reason        string           `json:"reason,omitempty"`
}

// ScheduleState persists the cleanup schedule plus any preserved legacy
// approvals awaiting explicit replacement. RuleSetVersion records the tool
// payload removal rule set approved by a saved schedule.
type ScheduleState struct {
	Revision         int64               `json:"revision"`
	Enabled          bool                `json:"enabled"`
	Scope            Scope               `json:"scope,omitempty"`
	Age              Age                 `json:"age,omitempty"`
	Categories       []CategorySelection `json:"categories,omitempty"`
	BackupChoice     string              `json:"backup_choice,omitempty"`
	PreparationState string              `json:"preparation_state,omitempty"`
	Receipt          string              `json:"receipt,omitempty"`
	ApprovedRevision int64               `json:"approved_revision,omitempty"`
	NextDueAt        *time.Time          `json:"next_due_at,omitempty"`
	LastOutcome      string              `json:"last_outcome,omitempty"`
	DisabledReason   string              `json:"disabled_reason,omitempty"`
	Rules            []ScheduleRule      `json:"rules,omitempty"`
	Replaced         bool                `json:"replaced,omitempty"`
	RuleSetVersion   int                 `json:"rule_set_version,omitempty"`
}

type ScheduleRule struct {
	ID               string             `json:"id"`
	Source           string             `json:"source"`
	Scope            Scope              `json:"scope"`
	Age              Age                `json:"age,omitempty"`
	Categories       []CategorySchedule `json:"categories"`
	Enabled          bool               `json:"enabled"`
	BackupChoice     string             `json:"backup_choice,omitempty"`
	PreparationState string             `json:"preparation_state,omitempty"`
	Receipt          string             `json:"receipt,omitempty"`
	ApprovedRevision int64              `json:"approved_revision,omitempty"`
	FirstMutation    bool               `json:"first_mutation,omitempty"`
	PolicyRevision   int64              `json:"policy_revision,omitempty"`
	NextDueAt        *time.Time         `json:"next_due_at,omitempty"`
	LastDueAt        *time.Time         `json:"last_due_at,omitempty"`
	LastOutcome      string             `json:"last_outcome,omitempty"`
	RuleSetVersion   int                `json:"rule_set_version,omitempty"`
}

type CategorySchedule struct {
	ID      string `json:"id"`
	Enabled bool   `json:"enabled"`
	Age     Age    `json:"age"`
}

// AdoptionState records the single durable scheduler ownership claim.
type AdoptionState struct {
	Adopted        bool       `json:"adopted"`
	Status         string     `json:"status"`
	Reason         string     `json:"reason,omitempty"`
	ClaimID        string     `json:"claim_id,omitempty"`
	ClaimedAt      *time.Time `json:"claimed_at,omitempty"`
	AdoptedAt      *time.Time `json:"adopted_at,omitempty"`
	LegacyDisarmed bool       `json:"legacy_disarmed,omitempty"`
}

type ScheduleView struct {
	Revision         int64               `json:"revision"`
	Enabled          bool                `json:"enabled"`
	Scope            Scope               `json:"scope,omitempty"`
	Age              Age                 `json:"age,omitempty"`
	Categories       []CategorySelection `json:"categories,omitempty"`
	BackupChoice     string              `json:"backup_choice,omitempty"`
	PreparationState string              `json:"preparation_state,omitempty"`
	ApprovedRevision int64               `json:"approved_revision,omitempty"`
	NextDueAt        *time.Time          `json:"next_due_at,omitempty"`
	LastOutcome      string              `json:"last_outcome,omitempty"`
	DisabledReason   string              `json:"disabled_reason,omitempty"`
	Rules            []ScheduleRuleView  `json:"rules,omitempty"`
	Replaced         bool                `json:"replaced,omitempty"`
}

type ScheduleRuleView struct {
	ID               string             `json:"id"`
	Source           string             `json:"source"`
	Scope            Scope              `json:"scope"`
	Age              Age                `json:"age,omitempty"`
	Categories       []CategorySchedule `json:"categories"`
	Enabled          bool               `json:"enabled"`
	BackupChoice     string             `json:"backup_choice,omitempty"`
	PreparationState string             `json:"preparation_state,omitempty"`
	ApprovedRevision int64              `json:"approved_revision,omitempty"`
	PolicyRevision   int64              `json:"policy_revision,omitempty"`
	NextDueAt        *time.Time         `json:"next_due_at,omitempty"`
	LastOutcome      string             `json:"last_outcome,omitempty"`
}

type AdoptionView struct {
	Adopted   bool       `json:"adopted"`
	Status    string     `json:"status"`
	Reason    string     `json:"reason,omitempty"`
	AdoptedAt *time.Time `json:"adopted_at,omitempty"`
}

func scheduleView(state *ScheduleState) *ScheduleView {
	if state == nil {
		return nil
	}
	out := &ScheduleView{
		Revision: state.Revision, Enabled: state.Enabled, Scope: state.Scope,
		Age: state.Age, Categories: append([]CategorySelection(nil), state.Categories...),
		BackupChoice: state.BackupChoice, PreparationState: state.PreparationState,
		ApprovedRevision: state.ApprovedRevision, NextDueAt: state.NextDueAt,
		LastOutcome: state.LastOutcome, DisabledReason: state.DisabledReason,
		Replaced: state.Replaced,
	}
	for _, rule := range state.Rules {
		out.Rules = append(out.Rules, ScheduleRuleView{
			ID: rule.ID, Source: rule.Source, Scope: rule.Scope, Age: rule.Age,
			Categories: append([]CategorySchedule(nil), rule.Categories...),
			Enabled:    rule.Enabled, BackupChoice: rule.BackupChoice,
			PreparationState: rule.PreparationState, ApprovedRevision: rule.ApprovedRevision,
			PolicyRevision: rule.PolicyRevision, NextDueAt: rule.NextDueAt, LastOutcome: rule.LastOutcome,
		})
	}
	return out
}

func adoptionView(state *AdoptionState) *AdoptionView {
	if state == nil {
		return nil
	}
	return &AdoptionView{Adopted: state.Adopted, Status: state.Status, Reason: state.Reason, AdoptedAt: state.AdoptedAt}
}

// Run is the durable one-time run claim.
type Run struct {
	ID                string              `json:"id"`
	RequestID         string              `json:"request_id"`
	PreviewID         string              `json:"preview_id"`
	ActorID           string              `json:"actor_id,omitempty"`
	Generation        uint64              `json:"generation"`
	Selection         NormalizedSelection `json:"selection"`
	ManifestDigest    string              `json:"manifest_digest"`
	BackupChoice      string              `json:"backup_choice"`
	BackupTrusted     bool                `json:"backup_trusted,omitempty"`
	ShrinkRequested   bool                `json:"shrink_requested"`
	State             string              `json:"state"`
	Phase             string              `json:"phase"`
	CancelRequested   bool                `json:"cancel_requested,omitempty"`
	CancelAllowed     bool                `json:"cancel_allowed"`
	StartedAt         time.Time           `json:"started_at"`
	UpdatedAt         time.Time           `json:"updated_at"`
	FinishedAt        *time.Time          `json:"finished_at,omitempty"`
	PageIndex         int                 `json:"page_index"`
	AppliedRows       int64               `json:"applied_rows"`
	AppliedBytes      int64               `json:"applied_bytes"`
	Skipped           map[string]int64    `json:"skipped,omitempty"`
	Error             string              `json:"error,omitempty"`
	Backup            BackupResult        `json:"backup"`
	Cleanup           CleanupResult       `json:"cleanup"`
	Shrink            ShrinkResult        `json:"shrink"`
	Measurements      RunMeasurements     `json:"measurements"`
	BackupReceipt     string              `json:"backup_receipt,omitempty"`
	BackupPath        string              `json:"backup_path,omitempty"`
	BeforeMeasurement *volumeMeasure      `json:"before_measurement,omitempty"`

	// Scheduled runs scan their approved selection into run-owned manifest
	// pages before entering the same guarded mutation stages as manual runs.
	ScheduleTarget   string      `json:"schedule_target,omitempty"`
	ScheduleRevision int64       `json:"schedule_revision,omitempty"`
	ScanDone         bool        `json:"scan_done,omitempty"`
	ScanCursor       Cursor      `json:"scan_cursor,omitempty"`
	ScanUpper        UpperBounds `json:"scan_upper,omitempty"`
	Coverage         Coverage    `json:"coverage,omitempty"`
	VerifiedChain    string      `json:"verified_chain,omitempty"`
}

type volumeMeasure struct {
	Database *int64 `json:"database,omitempty"`
	WAL      *int64 `json:"wal,omitempty"`
	Backups  *int64 `json:"backups,omitempty"`
	Recovery *int64 `json:"recovery,omitempty"`
	DiskFree *int64 `json:"disk_free,omitempty"`
	Measured bool   `json:"measured,omitempty"`
	Reason   string `json:"reason,omitempty"`
}

// RunView is the sanitized public run/receipt projection.
type RunView struct {
	ID              string           `json:"id,omitempty"`
	RequestID       string           `json:"request_id,omitempty"`
	PreviewID       string           `json:"preview_id,omitempty"`
	Generation      uint64           `json:"generation,omitempty"`
	State           string           `json:"state"`
	Phase           string           `json:"phase"`
	CancelRequested bool             `json:"cancel_requested,omitempty"`
	CancelAllowed   bool             `json:"cancel_allowed,omitempty"`
	StartedAt       time.Time        `json:"started_at,omitempty"`
	UpdatedAt       time.Time        `json:"updated_at,omitempty"`
	FinishedAt      *time.Time       `json:"finished_at,omitempty"`
	AppliedRows     int64            `json:"applied_rows,omitempty"`
	AppliedBytes    int64            `json:"removed_bytes,omitempty"`
	PagesCommitted  int              `json:"pages_committed,omitempty"`
	Skipped         map[string]int64 `json:"skipped,omitempty"`
	Error           string           `json:"error,omitempty"`
	Backup          *BackupResult    `json:"backup,omitempty"`
	Cleanup         *CleanupResult   `json:"cleanup,omitempty"`
	Shrink          *ShrinkResult    `json:"shrink,omitempty"`
	Measurements    *RunMeasurements `json:"measurements,omitempty"`
	Coverage        *Coverage        `json:"coverage,omitempty"`
	Stale           bool             `json:"stale,omitempty"`
}

func runView(run *Run) RunView {
	if run == nil {
		return RunView{}
	}
	backup := run.Backup
	cleanup := run.Cleanup
	shrink := run.Shrink
	measurements := run.Measurements
	cleanup.Skipped = cloneCounts(run.Skipped)
	view := RunView{
		ID: run.ID, RequestID: run.RequestID, PreviewID: run.PreviewID, Generation: run.Generation,
		State: run.State, Phase: run.Phase, CancelRequested: run.CancelRequested,
		CancelAllowed: run.CancelAllowed, StartedAt: run.StartedAt, UpdatedAt: run.UpdatedAt,
		FinishedAt: run.FinishedAt, AppliedRows: run.AppliedRows, AppliedBytes: run.AppliedBytes,
		PagesCommitted: run.PageIndex, Skipped: cloneCounts(run.Skipped), Error: run.Error,
		Backup: &backup, Cleanup: &cleanup, Shrink: &shrink, Measurements: &measurements,
	}
	if run.ScheduleTarget != "" {
		coverage := run.Coverage
		view.Coverage = &coverage
	}
	return view
}

func cloneCounts(in map[string]int64) map[string]int64 {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]int64, len(in))
	for key, value := range in {
		out[key] = value
	}
	return out
}

// CleanupCapabilities is optionally implemented by a live candidate adapter.
type CleanupCapabilities interface {
	Capabilities(ctx context.Context) []CategoryCapability
}

// Coverage describes how much of the selected cohort was actually measured.
type Coverage struct {
	Complete     bool   `json:"complete"`
	Partial      bool   `json:"partial"`
	Checked      int64  `json:"checked"`
	LimitReached bool   `json:"limit_reached,omitempty"`
	Reason       string `json:"reason,omitempty"`
}

// CategoryEstimate carries one category's measured candidate totals.
type CategoryEstimate struct {
	ID               string           `json:"id"`
	Enabled          bool             `json:"enabled"`
	Age              Age              `json:"age"`
	Cutoff           time.Time        `json:"cutoff"`
	Rows             int64            `json:"rows"`
	LogicalBytes     int64            `json:"logical_removal_bytes"`
	AllocatedBytes   int64            `json:"allocated_bytes"`
	ExternalBytes    int64            `json:"external_storage_bytes"`
	DiskSavingsKnown bool             `json:"disk_savings_known"`
	Available        bool             `json:"available"`
	Reason           string           `json:"reason,omitempty"`
	Complete         bool             `json:"complete"`
	Skipped          map[string]int64 `json:"skipped,omitempty"`
}

// OperationView is the sanitized-by-role analysis/cleanup operation summary.
type OperationView struct {
	ID              string             `json:"id,omitempty"`
	PreviewID       string             `json:"preview_id,omitempty"`
	Kind            string             `json:"kind"`
	State           string             `json:"state"`
	Phase           string             `json:"phase"`
	Scope           Scope              `json:"scope,omitempty"`
	SelectionDigest string             `json:"selection_digest,omitempty"`
	Categories      []CategoryEstimate `json:"categories,omitempty"`
	SelectedBytes   int64              `json:"selected_estimate_bytes,omitempty"`
	Coverage        Coverage           `json:"coverage"`
	Checked         int64              `json:"checked,omitempty"`
	Skipped         map[string]int64   `json:"skipped,omitempty"`
	StartedAt       time.Time          `json:"started_at,omitempty"`
	FinishedAt      *time.Time         `json:"finished_at,omitempty"`
	UpdatedAt       time.Time          `json:"updated_at,omitempty"`
	ExpiresAt       *time.Time         `json:"expires_at,omitempty"`
	Expired         bool               `json:"expired,omitempty"`
	Stale           bool               `json:"stale,omitempty"`
	Error           string             `json:"error,omitempty"`
	ManifestDigest  string             `json:"manifest_digest,omitempty"`
	Revision        int64              `json:"revision,omitempty"`
}

// SourceMeasurement is one bounded local storage measurement.
type SourceMeasurement struct {
	Key        string     `json:"key"`
	Status     string     `json:"status"`
	SizeBytes  *int64     `json:"size_bytes,omitempty"`
	MeasuredAt *time.Time `json:"measured_at,omitempty"`
	Reason     string     `json:"reason,omitempty"`
	Warning    string     `json:"warning,omitempty"`
}

// StorageStatus reports separately attributed measurements and growth.
type StorageStatus struct {
	Driver                     string               `json:"driver,omitempty"`
	Sources                    []SourceMeasurement  `json:"sources"`
	Growth                     *database.SizeGrowth `json:"growth,omitempty"`
	ReusableBytes              *int64               `json:"reusable_bytes,omitempty"`
	PageSize                   int64                `json:"page_size,omitempty"`
	FreelistCount              int64                `json:"freelist_count,omitempty"`
	LogicalOnly                bool                 `json:"logical_only"`
	PhysicalBreakdownAvailable bool                 `json:"physical_breakdown_available"`
	SampledAt                  *time.Time           `json:"sampled_at,omitempty"`
	Database                   *database.Stats      `json:"database,omitempty"`
	BackupDirectory            string               `json:"backup_directory,omitempty"`
	FreeBytes                  *int64               `json:"free_bytes,omitempty"`
	FreeReason                 string               `json:"free_reason,omitempty"`
	BackupRequirementBytes     *int64               `json:"backup_requirement_bytes,omitempty"`
	BackupRequirementReason    string               `json:"backup_requirement_reason,omitempty"`
	ShrinkRequirementBytes     *int64               `json:"shrink_requirement_bytes,omitempty"`
}

// Status is the GET /database/cleanup response. Member views omit operation
// handles, candidate details, backup locations and receipts.
type RunLookupView struct {
	RunID    string `json:"run_id"`
	Retained bool   `json:"retained"`
}

type Status struct {
	Supported        bool                 `json:"supported"`
	Generation       uint64               `json:"generation"`
	Phase            string               `json:"phase"`
	Capabilities     []CategoryCapability `json:"capabilities"`
	Storage          StorageStatus        `json:"storage"`
	Active           *OperationView       `json:"active,omitempty"`
	Last             *OperationView       `json:"last,omitempty"`
	Run              *RunView             `json:"run,omitempty"`
	RunLookup        *RunLookupView       `json:"run_lookup,omitempty"`
	Schedule         *ScheduleView        `json:"schedule,omitempty"`
	Adoption         *AdoptionView        `json:"adoption,omitempty"`
	OperationID      string               `json:"operation_id,omitempty"`
	PreviewID        string               `json:"preview_id,omitempty"`
	PreviewExpiresAt *time.Time           `json:"preview_expires_at,omitempty"`
	PreviewExpired   bool                 `json:"preview_expired,omitempty"`
	PreviewStale     bool                 `json:"preview_stale,omitempty"`
	ManifestDigest   string               `json:"manifest_digest,omitempty"`
}

// Operation is the persisted operation record.
type Operation struct {
	ID              string              `json:"id"`
	PreviewID       string              `json:"preview_id,omitempty"`
	Kind            string              `json:"kind"`
	State           string              `json:"state"`
	Phase           string              `json:"phase"`
	Scope           Scope               `json:"scope"`
	SelectionDigest string              `json:"selection_digest"`
	Selection       NormalizedSelection `json:"selection"`
	Categories      []CategoryEstimate  `json:"categories,omitempty"`
	SelectedBytes   int64               `json:"selected_estimate_bytes"`
	Coverage        Coverage            `json:"coverage"`
	Checked         int64               `json:"checked"`
	Skipped         map[string]int64    `json:"skipped,omitempty"`
	StartedAt       time.Time           `json:"started_at"`
	FinishedAt      *time.Time          `json:"finished_at,omitempty"`
	UpdatedAt       time.Time           `json:"updated_at"`
	ExpiresAt       *time.Time          `json:"expires_at,omitempty"`
	Error           string              `json:"error,omitempty"`
	Cursor          Cursor              `json:"cursor,omitempty"`
	Upper           UpperBounds         `json:"upper,omitempty"`
	Generation      uint64              `json:"generation,omitempty"`
	ManifestDigest  string              `json:"manifest_digest,omitempty"`
	Partial         bool                `json:"partial,omitempty"`
	LimitReached    bool                `json:"limit_reached,omitempty"`
	ConsumedBy      string              `json:"consumed_by,omitempty"`
}

// Manifest is the persisted preview membership manifest.
// Manifest is the small header stored under the preview ID. Pages are stored
// individually so appending one page never rewrites earlier pages.
type Manifest struct {
	Version         int            `json:"version"`
	PreviewID       string         `json:"preview_id"`
	SelectionDigest string         `json:"selection_digest"`
	Generation      uint64         `json:"generation,omitempty"`
	PageCount       int            `json:"page_count,omitempty"`
	Pages           []ManifestPage `json:"pages,omitempty"`
	CreatedAt       time.Time      `json:"created_at,omitempty"`
	Digest          string         `json:"digest,omitempty"`
}

type ManifestPage struct {
	Index       int             `json:"index"`
	Category    string          `json:"category"`
	Items       []CandidateItem `json:"items"`
	Digest      string          `json:"digest"`
	ChainDigest string          `json:"chain_digest,omitempty"`
}

func manifestPageDigest(category string, items []CandidateItem) string {
	payload, _ := json.Marshal(struct {
		Category string          `json:"category"`
		Items    []CandidateItem `json:"items"`
	}{Category: category, Items: items})
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:])
}

func manifestChainDigest(previous, pageDigest string) string {
	sum := sha256.Sum256([]byte(previous + "\x00" + pageDigest))
	return hex.EncodeToString(sum[:])
}
