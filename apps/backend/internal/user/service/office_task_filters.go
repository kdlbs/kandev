package service

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	officemodels "github.com/kdlbs/kandev/apps/backend/internal/office/models"
	"github.com/kdlbs/kandev/apps/backend/internal/user/models"
)

func (s *Service) validateWorkspaceSettingsPatches(ctx context.Context, req *UpdateUserSettingsRequest, ids []string) error {
	if err := s.validateSidebarWorkspacePatch(ctx, req, ids); err != nil {
		return err
	}
	if err := s.validateSidebarLayoutPatch(ctx, req, ids); err != nil {
		return err
	}
	return validateOfficeTaskFiltersPatch(req.OfficeTaskFilters, ids)
}

func validateOfficeTaskFiltersPatch(patch *models.OfficeTaskFiltersPatch, workspaceIDs []string) error {
	if patch == nil {
		return nil
	}
	if !slices.Contains(workspaceIDs, patch.WorkspaceID) {
		return fmt.Errorf("%w: invalid Office task filter workspace", ErrValidation)
	}
	statuses, priorities := officemodels.AllStatuses(), officemodels.AllPriorities()
	for _, field := range []struct {
		name   string
		values *[]string
		limit  int
		valid  func(string) bool
	}{
		{"statuses", patch.Statuses, len(statuses), func(id string) bool {
			return slices.ContainsFunc(statuses, func(status officemodels.StatusMeta) bool { return status.ID == id })
		}},
		{"priorities", patch.Priorities, len(priorities), func(id string) bool {
			return slices.ContainsFunc(priorities, func(priority officemodels.PriorityMeta) bool { return priority.ID == id })
		}},
		{"assignee_ids", patch.AssigneeIDs, 100, validFilterID},
		{"project_ids", patch.ProjectIDs, 1, validFilterID},
	} {
		if field.values == nil {
			continue
		}
		if len(*field.values) > field.limit {
			return fmt.Errorf("%w: too many Office task filter %s", ErrValidation, field.name)
		}
		for _, value := range *field.values {
			if !field.valid(value) {
				return fmt.Errorf("%w: invalid Office task filter %s", ErrValidation, field.name)
			}
		}
	}
	return nil
}

func validFilterID(id string) bool {
	return id != "" && len(id) <= 255 && id == strings.TrimSpace(id)
}

func applyOfficeTaskFiltersPatch(settings *models.UserSettings, patch *models.OfficeTaskFiltersPatch) {
	if patch == nil {
		return
	}
	filters, exists := settings.OfficeTaskFiltersByWorkspace[patch.WorkspaceID]
	if patch.ImportIfAbsent && exists {
		return
	}
	if patch.Statuses != nil {
		filters.Statuses = append([]string(nil), (*patch.Statuses)...)
	}
	if patch.Priorities != nil {
		filters.Priorities = append([]string(nil), (*patch.Priorities)...)
	}
	if patch.AssigneeIDs != nil {
		filters.AssigneeIDs = append([]string(nil), (*patch.AssigneeIDs)...)
	}
	if patch.ProjectIDs != nil {
		filters.ProjectIDs = append([]string(nil), (*patch.ProjectIDs)...)
	}
	entries := maps.Clone(settings.OfficeTaskFiltersByWorkspace)
	if entries == nil {
		entries = make(map[string]models.OfficeTaskFilters)
	}
	entries[patch.WorkspaceID] = filters
	settings.OfficeTaskFiltersByWorkspace = entries
}
