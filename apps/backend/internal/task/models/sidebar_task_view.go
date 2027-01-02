package models

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/kdlbs/kandev/pluginsdk"
)

const (
	MaxSidebarTaskPageSize      = 100
	MaxSidebarViewClauses       = 20
	MaxSidebarViewListValues    = 1000
	MaxSidebarViewValueBytes    = 256
	MaxSidebarTaskSearchBytes   = 256
	MaxSidebarViewPreferenceIDs = 10000
	MaxSidebarViewSortRules     = 10
)

var ErrSidebarGroupingUnavailable = errors.New("sidebar grouping unavailable")

// SidebarTaskViewQuery is the complete, untrusted view description sent by a
// sidebar client. Workspace authorization is performed by the service and is
// never inferred from this value.
type SidebarTaskViewQuery struct {
	SearchQuery        string                  `json:"query,omitempty"`
	Filters            []SidebarTaskViewClause `json:"filters"`
	Sort               SidebarTaskViewSort     `json:"sort"`
	Group              string                  `json:"group"`
	CollapsedGroupKeys []string                `json:"collapsed_group_keys"`
	DisclosureViewID   string                  `json:"disclosure_view_id,omitempty"`
	CollapsedTaskIDs   []string                `json:"collapsed_task_ids"`
	Page               int                     `json:"page"`
	PageSize           int                     `json:"page_size"`
	Locale             string                  `json:"locale"`
	GroupingRevision   string                  `json:"grouping_revision,omitempty"`
	GroupingGeneration string                  `json:"grouping_generation,omitempty"`
}

type SidebarTaskViewSort struct {
	Key       string                         `json:"key"`
	Direction string                         `json:"direction"`
	Color     string                         `json:"color,omitempty"`
	ThenBy    []SidebarTaskViewSortCriterion `json:"then_by,omitempty"`
}

type SidebarTaskViewSortCriterion struct {
	Key       string `json:"key"`
	Direction string `json:"direction"`
	Color     string `json:"color,omitempty"`
}

// Criteria expands the compatibility composite into its current flat chain.
func (sort SidebarTaskViewSort) Criteria() []SidebarTaskViewSortCriterion {
	if sort.Key == "runningFirstActivity" && len(sort.ThenBy) == 0 {
		return []SidebarTaskViewSortCriterion{
			{Key: "running", Direction: "desc"},
			{Key: "lastActivityAt", Direction: "desc"},
		}
	}
	criteria := make([]SidebarTaskViewSortCriterion, 0, 1+len(sort.ThenBy))
	criteria = append(criteria, SidebarTaskViewSortCriterion{Key: sort.Key, Direction: sort.Direction, Color: sort.Color})
	criteria = append(criteria, sort.ThenBy...)
	return criteria
}

type SidebarTaskViewClause struct {
	Dimension string          `json:"dimension"`
	Op        string          `json:"op"`
	Value     json.RawMessage `json:"value"`
}

// SidebarTaskViewPreferences are authenticated user settings. They are
// supplied by the settings service, not accepted from the query body.
type SidebarTaskViewPreferences struct {
	ParkedTaskIDs           []string                  `json:"-"`
	PinnedTaskIDs           []string                  `json:"pinned_task_ids"`
	OrderedTaskIDs          []string                  `json:"ordered_task_ids"`
	SubtaskOrderByParentID  map[string][]string       `json:"subtask_order_by_parent_id"`
	ColorSettings           *SidebarTaskColorSettings `json:"-"`
	PluginGrouping          *SidebarPluginGrouping    `json:"-"`
	SavedCollapsedGroupKeys []string                  `json:"-"`
}

// SidebarPluginGrouping is verified by the host before opening the task read
// snapshot. It cannot be supplied by a sidebar query or preference payload.
type SidebarPluginGrouping struct {
	Reference  string
	Generation string
	Snapshot   *pluginsdk.SidebarGroupingSnapshot
}

// SidebarTaskColorSettings is a read-only projection of authenticated user
// settings used to rank rows. It is never accepted from the query body.
type SidebarTaskColorSettings struct {
	ManualColors map[string]*string `json:"manual_colors"`
	Automation   json.RawMessage    `json:"automation"`
}

type SidebarTaskPageEntry struct {
	Kind             string `json:"kind"`
	TaskID           string `json:"task_id,omitempty"`
	GroupKey         string `json:"group_key,omitempty"`
	GroupLabel       string `json:"group_label,omitempty"`
	GroupColor       string `json:"group_color,omitempty"`
	WorkflowName     string `json:"workflow_name,omitempty"`
	StepName         string `json:"workflow_step_name,omitempty"`
	StepColor        string `json:"workflow_step_color,omitempty"`
	Depth            int    `json:"depth,omitempty"`
	ParentID         string `json:"parent_id,omitempty"`
	ParentTitle      string `json:"parent_title,omitempty"`
	Continuation     bool   `json:"continuation,omitempty"`
	MatchingCount    int    `json:"matching_count,omitempty"`
	WIPQueuePosition int    `json:"wip_queue_position,omitempty"`
	WIPQueueTotal    int    `json:"wip_queue_total,omitempty"`
	SubtaskCount     int    `json:"subtask_count,omitempty"`
	// RunningSubtaskCount counts included descendants that have a running session.
	RunningSubtaskCount int `json:"running_subtask_count,omitempty"`
}

type SidebarTaskPageResult struct {
	QueryKey           string                 `json:"query_key"`
	Page               int                    `json:"page"`
	PageSize           int                    `json:"page_size"`
	TotalEntries       int                    `json:"total_entries"`
	GroupingKeys       []string               `json:"grouping_keys,omitempty"`
	TotalTasks         int                    `json:"total_tasks"`
	TotalVisibleTasks  int                    `json:"total_visible_tasks"`
	HasPrevious        bool                   `json:"has_previous"`
	HasNext            bool                   `json:"has_next"`
	Entries            []SidebarTaskPageEntry `json:"entries"`
	GroupingRevision   string                 `json:"grouping_revision,omitempty"`
	GroupingGeneration string                 `json:"grouping_generation,omitempty"`
	Tasks              []*Task                `json:"-"`
}

// SidebarQueryValidationError exposes only safe query correction metadata.
type SidebarQueryValidationError struct {
	Reason      string `json:"reason"`
	FilterIndex *int   `json:"filter_index,omitempty"`
	SortIndex   *int   `json:"sort_index,omitempty"`
	Limit       int    `json:"limit,omitempty"`
	message     string
}

func (e *SidebarQueryValidationError) Error() string {
	if e.FilterIndex != nil {
		return fmt.Sprintf("filter %d: %s", *e.FilterIndex, e.message)
	}
	if e.SortIndex != nil {
		return fmt.Sprintf("sort rule %d: %s", *e.SortIndex, e.message)
	}
	return e.message
}

func sidebarValidationError(reason, message string, limit int) *SidebarQueryValidationError {
	return &SidebarQueryValidationError{Reason: reason, message: message, Limit: limit}
}

func (q SidebarTaskViewQuery) Validate() error {
	if len(q.SearchQuery) > MaxSidebarTaskSearchBytes {
		return sidebarValidationError("search_length", "search query is too long", MaxSidebarTaskSearchBytes)
	}
	if q.Page < 1 {
		return sidebarValidationError("page_bounds", "page must be positive", 0)
	}
	if q.PageSize < 1 || q.PageSize > MaxSidebarTaskPageSize {
		return sidebarValidationError("page_bounds", "unsupported page size", MaxSidebarTaskPageSize)
	}
	if err := validateSidebarSort(q.Sort); err != nil {
		return err
	}
	_, _, pluginGroup := pluginsdk.ParseSidebarGroupingReference(q.Group)
	if q.DisclosureViewID != "" && (!pluginGroup || len(q.CollapsedGroupKeys) > 0) {
		return sidebarValidationError("disclosure", "saved disclosure requires a plugin view without inline keys", 0)
	}
	if !pluginGroup && !oneOf(q.Group, "none", "repository", "workflow", "workflowStep", "executorType", "state") {
		return sidebarValidationError("grouping", "unsupported group", 0)
	}
	if len(q.Filters) > MaxSidebarViewClauses {
		return sidebarValidationError("clause_count", "too many filters", MaxSidebarViewClauses)
	}
	if len(q.CollapsedGroupKeys)+len(q.CollapsedTaskIDs) > MaxSidebarViewPreferenceIDs {
		return sidebarValidationError("collapsed_count", "too many collapsed sidebar entries", MaxSidebarViewPreferenceIDs)
	}
	for index, clause := range q.Filters {
		if err := validateSidebarTaskViewClause(clause); err != nil {
			err.FilterIndex = &index
			return err
		}
	}
	if !oneOf(q.Locale, "en", "pt-pt", "zh-cn", "zh-hk", "zh-tw", "ja", "ko", "fr", "ru", "pseudo") {
		return sidebarValidationError("locale", "unsupported locale", 0)
	}
	return nil
}

func validateSidebarSort(sort SidebarTaskViewSort) *SidebarQueryValidationError {
	criteria := sort.Criteria()
	if len(criteria) < 1 || len(criteria) > MaxSidebarViewSortRules {
		return sidebarValidationError("sort_count", "unsupported number of sort rules", MaxSidebarViewSortRules)
	}
	if sort.Key == "runningFirstActivity" && len(sort.ThenBy) > 0 {
		index := 0
		err := sidebarValidationError("sorting", "legacy composite sort cannot have secondary rules", 0)
		err.SortIndex = &index
		return err
	}
	seenKeys := make(map[string]struct{}, len(criteria))
	seenColors := make(map[string]struct{}, len(criteria))
	for index, criterion := range criteria {
		if err := validateSidebarSortCriterion(criterion, index, len(criteria), seenKeys, seenColors); err != nil {
			return err
		}
	}
	return nil
}

func validateSidebarSortCriterion(
	criterion SidebarTaskViewSortCriterion,
	index, criteriaCount int,
	seenKeys, seenColors map[string]struct{},
) *SidebarQueryValidationError {
	if !oneOf(criterion.Key, "state", "updatedAt", "lastActivityAt", "createdAt", "title", "priority", "running", "color", "custom") {
		return sidebarSortValidationError("unsupported sort key", index)
	}
	if criterion.Key == "custom" && criteriaCount != 1 {
		return sidebarSortValidationError("custom sort must stand alone", index)
	}
	if !oneOf(criterion.Direction, "asc", "desc") {
		return sidebarSortValidationError("unsupported sort direction", index)
	}
	if criterion.Key == "color" {
		if !oneOf(criterion.Color, "gray", "red", "orange", "yellow", "green", "cyan", "blue", "indigo", "purple", "pink") {
			return sidebarSortValidationError("unsupported preferred color", index)
		}
		if _, duplicate := seenColors[criterion.Color]; duplicate {
			return sidebarSortValidationError("duplicate preferred color", index)
		}
		seenColors[criterion.Color] = struct{}{}
	} else if criterion.Color != "" {
		return sidebarSortValidationError("color is only valid for color sort rules", index)
	}
	if criterion.Key != "color" {
		if _, duplicate := seenKeys[criterion.Key]; duplicate {
			return sidebarSortValidationError("duplicate sort field", index)
		}
		seenKeys[criterion.Key] = struct{}{}
	}
	return nil
}

func sidebarSortValidationError(message string, index int) *SidebarQueryValidationError {
	err := sidebarValidationError("sorting", message, 0)
	err.SortIndex = &index
	return err
}

func validateSidebarTaskViewClause(clause SidebarTaskViewClause) *SidebarQueryValidationError {
	if !oneOf(clause.Dimension, "archived", "state", "workflow", "workflowStep", "executorType", "repository", "hasDiff", "hasPR", "isPRReview", "isIssueWatch", "titleMatch") {
		return sidebarValidationError("invalid_clause", "unsupported dimension", 0)
	}
	if !oneOf(clause.Op, "is", "is_not", "in", "not_in", "matches", "not_matches") {
		return sidebarValidationError("invalid_clause", "unsupported operator", 0)
	}
	if (clause.Op == "matches" || clause.Op == "not_matches") && clause.Dimension != "titleMatch" {
		return sidebarValidationError("invalid_clause", "text matching is supported only for titleMatch", 0)
	}
	return validateSidebarTaskClauseValue(clause)
}

func validateSidebarTaskClauseValue(clause SidebarTaskViewClause) *SidebarQueryValidationError {
	if clause.Op == "in" || clause.Op == "not_in" {
		var values []json.RawMessage
		if err := json.Unmarshal(clause.Value, &values); err != nil || values == nil {
			return sidebarValidationError("invalid_clause", "in and not_in require an array value", 0)
		}
		if len(values) > MaxSidebarViewListValues {
			return sidebarValidationError("list_count", "too many selected values", MaxSidebarViewListValues)
		}
		for _, value := range values {
			if err := validateSidebarTaskFilterValue(clause.Dimension, value); err != nil {
				return err
			}
		}
		return nil
	}
	return validateSidebarTaskFilterValue(clause.Dimension, clause.Value)
}

func validateSidebarTaskFilterValue(dimension string, raw json.RawMessage) *SidebarQueryValidationError {
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return sidebarValidationError("invalid_clause", "value must not be null", 0)
	}
	if oneOf(dimension, "archived", "hasDiff", "hasPR", "isPRReview", "isIssueWatch") {
		var value bool
		if err := json.Unmarshal(raw, &value); err != nil {
			return sidebarValidationError("invalid_clause", "this dimension requires a boolean value", 0)
		}
		return nil
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return sidebarValidationError("invalid_clause", "this dimension requires a string value", 0)
	}
	if len(value) > MaxSidebarViewValueBytes {
		return sidebarValidationError("scalar_length", "selected value is too long", MaxSidebarViewValueBytes)
	}
	if dimension == "state" && !oneOf(value, "review", "in_progress", "backlog") {
		return sidebarValidationError("invalid_clause", "unsupported state bucket", 0)
	}
	return nil
}

func oneOf(value string, values ...string) bool {
	for _, candidate := range values {
		if value == candidate {
			return true
		}
	}
	return false
}
