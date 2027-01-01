package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/user/models"
	"github.com/kandev/kandev/internal/user/store"
	"go.uber.org/zap"
)

const maxRepositoryRecentUseCASAttempts = 3

var errRepositoryRecentUseRepositoryUnavailable = errors.New("repository recent-use repository unavailable")

func (s *Service) GetRepositoryRecentUse(ctx context.Context) ([]*models.RepositoryRecentUse, error) {
	if s.repositoryRecentUseRepo == nil {
		return nil, errRepositoryRecentUseRepositoryUnavailable
	}
	records, err := s.repositoryRecentUseRepo.ListRepositoryRecentUse(ctx, s.settingsUserID(ctx))
	if err != nil || s.sidebarWorkspaceAccess == nil {
		return records, err
	}
	workspaceIDs, err := s.sidebarWorkspaceAccess(ctx)
	if err != nil {
		return nil, err
	}
	visible := make(map[string]struct{}, len(workspaceIDs))
	for _, workspaceID := range workspaceIDs {
		visible[workspaceID] = struct{}{}
	}
	filtered := make([]*models.RepositoryRecentUse, 0, len(records))
	for _, record := range records {
		if record == nil {
			continue
		}
		if _, ok := visible[record.WorkspaceID]; ok {
			filtered = append(filtered, record)
		}
	}
	return filtered, nil
}

func (s *Service) RecordRepositoryRecentUse(
	ctx context.Context,
	workspaceID string,
	repositoryIDs []string,
) (*models.RepositoryRecentUse, error) {
	if strings.TrimSpace(workspaceID) == "" {
		return nil, fmt.Errorf("%w: workspace id is required", ErrValidation)
	}
	ids, err := normalizeRepositoryRecentUseIDs(repositoryIDs)
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, nil
	}
	if s.repositoryRecentUseRepo == nil {
		return nil, errRepositoryRecentUseRepositoryUnavailable
	}
	userID := s.settingsUserID(ctx)
	for attempt := 0; attempt < maxRepositoryRecentUseCASAttempts; attempt++ {
		current, err := s.currentRepositoryRecentUse(ctx, userID, workspaceID)
		if err != nil {
			return nil, err
		}
		if repositoryRecentUseHasPrefix(current.RepositoryIDs, ids) {
			return current, nil
		}
		next := buildRepositoryRecentUse(current, ids)
		updated, err := s.repositoryRecentUseRepo.UpsertRepositoryRecentUse(ctx, next, current.Revision)
		if errors.Is(err, store.ErrRepositoryRecentUseRevisionConflict) {
			continue
		}
		if err != nil {
			return nil, err
		}
		s.publishRepositoryRecentUseEvent(ctx, updated)
		return updated, nil
	}
	return nil, store.ErrRepositoryRecentUseRevisionConflict
}

func (s *Service) DeleteRepositoryRecentUseByWorkspace(ctx context.Context, workspaceID string) error {
	if s.repositoryRecentUseRepo == nil {
		return errRepositoryRecentUseRepositoryUnavailable
	}
	return s.repositoryRecentUseRepo.DeleteRepositoryRecentUseByWorkspace(ctx, workspaceID)
}

func normalizeRepositoryRecentUseIDs(repositoryIDs []string) ([]string, error) {
	ids := make([]string, 0, min(len(repositoryIDs), models.RepositoryRecentUseMaxRepositories))
	seen := make(map[string]struct{}, cap(ids))
	for _, repositoryID := range repositoryIDs {
		repositoryID = strings.TrimSpace(repositoryID)
		if repositoryID == "" {
			continue
		}
		if len(repositoryID) > models.RepositoryRecentUseMaxIDBytes {
			return nil, fmt.Errorf("%w: repository id exceeds %d bytes", ErrValidation, models.RepositoryRecentUseMaxIDBytes)
		}
		if _, exists := seen[repositoryID]; exists {
			continue
		}
		seen[repositoryID] = struct{}{}
		ids = append(ids, repositoryID)
		if len(ids) == models.RepositoryRecentUseMaxRepositories {
			break
		}
	}
	return ids, nil
}

func (s *Service) currentRepositoryRecentUse(
	ctx context.Context,
	userID, workspaceID string,
) (*models.RepositoryRecentUse, error) {
	record, err := s.repositoryRecentUseRepo.GetRepositoryRecentUse(ctx, userID, workspaceID)
	if errors.Is(err, sql.ErrNoRows) {
		return &models.RepositoryRecentUse{
			UserID:        userID,
			WorkspaceID:   workspaceID,
			RepositoryIDs: []string{},
		}, nil
	}
	return record, err
}

func repositoryRecentUseHasPrefix(current, requested []string) bool {
	if len(current) < len(requested) {
		return false
	}
	for index := range requested {
		if current[index] != requested[index] {
			return false
		}
	}
	return true
}

func buildRepositoryRecentUse(
	current *models.RepositoryRecentUse,
	requested []string,
) *models.RepositoryRecentUse {
	ids := make([]string, 0, models.RepositoryRecentUseMaxRepositories)
	seen := make(map[string]struct{}, models.RepositoryRecentUseMaxRepositories)
	for _, repositoryID := range requested {
		if _, exists := seen[repositoryID]; exists {
			continue
		}
		seen[repositoryID] = struct{}{}
		ids = append(ids, repositoryID)
	}
	for _, repositoryID := range current.RepositoryIDs {
		if len(ids) == models.RepositoryRecentUseMaxRepositories {
			break
		}
		if _, exists := seen[repositoryID]; exists {
			continue
		}
		seen[repositoryID] = struct{}{}
		ids = append(ids, repositoryID)
	}
	return &models.RepositoryRecentUse{
		UserID:        current.UserID,
		WorkspaceID:   current.WorkspaceID,
		RepositoryIDs: ids,
		Revision:      current.Revision + 1,
		UpdatedAt:     time.Now().UTC(),
	}
}

func (s *Service) publishRepositoryRecentUseEvent(ctx context.Context, record *models.RepositoryRecentUse) {
	if s.eventBus == nil || record == nil {
		return
	}
	data := map[string]interface{}{
		"user_id":        record.UserID,
		"workspace_id":   record.WorkspaceID,
		"repository_ids": append([]string(nil), record.RepositoryIDs...),
		"revision":       record.Revision,
		"updated_at":     record.UpdatedAt.Format(time.RFC3339),
	}
	if err := s.eventBus.Publish(
		ctx,
		events.UserRepositoryRecentUseUpdated,
		bus.NewEvent(events.UserRepositoryRecentUseUpdated, "user-service", data),
	); err != nil {
		s.logger.Error("failed to publish repository recent-use event", zap.Error(err))
	}
}
