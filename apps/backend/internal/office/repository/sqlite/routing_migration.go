package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	dbpkg "github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/office/models"
)

type routingMigrationReport struct {
	Warnings []models.RoutingMigrationWarning `json:"warnings"`
}

// GetRoutingMigrationWarnings returns the persisted legacy-routing migration
// warnings for a workspace. A missing marker table or row means no warnings.
func (r *Repository) GetRoutingMigrationWarnings(
	ctx context.Context, workspaceID string,
) ([]models.RoutingMigrationWarning, error) {
	if workspaceID == "" {
		return []models.RoutingMigrationWarning{}, nil
	}
	var raw string
	err := r.ro.GetContext(ctx, &raw,
		r.ro.Rebind(`SELECT report_json FROM office_routing_migration WHERE workspace_id = ?`),
		workspaceID)
	if errors.Is(err, sql.ErrNoRows) || dbpkg.IsMissingTableError(err) {
		return []models.RoutingMigrationWarning{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read office routing migration report: %w", err)
	}
	if strings.TrimSpace(raw) == "" {
		return []models.RoutingMigrationWarning{}, nil
	}
	var report routingMigrationReport
	if err := json.Unmarshal([]byte(raw), &report); err != nil {
		return nil, fmt.Errorf("decode office routing migration report: %w", err)
	}
	if report.Warnings == nil {
		return []models.RoutingMigrationWarning{}, nil
	}
	return report.Warnings, nil
}
