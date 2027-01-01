package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/kandev/kandev/internal/task/models"
)

var errUnreadableAppPreferences = errors.New("stored workspace app preferences are unreadable")

// SetWorkspaceAppsEnabled is configured before serving requests. While
// disabled, every workspace reads as having no saved app switches. The saved
// values stay in the database and apply again once enabled.
func (r *Repository) SetWorkspaceAppsEnabled(enabled bool) {
	r.workspaceAppsIgnored = !enabled
}

// OfficeApp reads one workspace's saved Office switch. A workspace without a
// row or saved preferences is on. Unreadable preferences are an error, so
// callers do not start work they may have been told to stop.
func (r *Repository) OfficeApp(ctx context.Context, workspaceID string) (models.OfficeApp, error) {
	if r.workspaceAppsIgnored {
		return models.OfficeApp{}, nil
	}
	var raw sql.NullString
	err := r.ro.QueryRowxContext(ctx, r.ro.Rebind(
		`SELECT app_preferences FROM workspaces WHERE id = ?`), workspaceID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && raw.String == "") {
		return models.OfficeApp{}, nil
	}
	if err != nil {
		return models.OfficeApp{}, fmt.Errorf("read workspace app preferences: %w", err)
	}
	preferences := decodeWorkspaceAppPreferences(raw.String)
	if preferences == nil {
		return models.OfficeApp{}, errUnreadableAppPreferences
	}
	return preferences.OfficeApp(), nil
}

// OfficeOffWorkspaceIDs lists the workspaces whose Office work must not be
// started. A row with unreadable preferences is listed too, which holds that
// workspace alone without stopping the others.
func (r *Repository) OfficeOffWorkspaceIDs(ctx context.Context) ([]string, error) {
	if r.workspaceAppsIgnored {
		return nil, nil
	}
	var rows []struct {
		ID  string `db:"id"`
		Raw string `db:"app_preferences"`
	}
	if err := r.ro.SelectContext(ctx, &rows,
		`SELECT id, app_preferences FROM workspaces WHERE COALESCE(app_preferences, '') != ''`,
	); err != nil {
		return nil, fmt.Errorf("list workspace app preferences: %w", err)
	}
	var off []string
	for _, row := range rows {
		preferences := decodeWorkspaceAppPreferences(row.Raw)
		if preferences == nil || preferences.OfficeApp().Off {
			off = append(off, row.ID)
		}
	}
	return off, nil
}
