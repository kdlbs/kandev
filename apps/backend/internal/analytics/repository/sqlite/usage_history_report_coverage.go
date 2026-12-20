package sqlite

import (
	"context"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/analytics/models"
)

func (r *Repository) usageReportCoverageTx(ctx context.Context, tx *sqlx.Tx, scope, generation string, filter models.SessionUsageFilter) (bool, bool, error) {
	postgres := r.db.DriverName() == usageDriverPostgres
	predicate := reportFactScopePredicateForEngine(scope, generation, filter, postgres)
	query := usageReportQuery{
		sql:  `SELECT EXISTS(SELECT 1` + reportFactJoinForFilter(filter, postgres) + ` WHERE ` + predicate.sql + ` AND c.coverage_kind<>'lifetime' AND c.usage_date<>'' AND c.calendar<>'')`,
		args: predicate.args,
	}
	query = reportUsageAppliedCTEPrefix(query, filter, postgres, scope, generation)
	var dated bool
	if err := tx.GetContext(ctx, &dated, r.db.Rebind(query.sql), query.args...); err != nil {
		return false, false, err
	}

	uncovered := reportUndatedRangeSourceForEngine(scope, generation, filter, postgres)
	query = usageReportQuery{
		sql:  `SELECT EXISTS(SELECT 1 FROM (` + uncovered.sql + `) undated_coverage)`,
		args: uncovered.args,
	}
	query = reportUsageAppliedCTEPrefix(query, filter, postgres, scope, generation)
	var undated bool
	if err := tx.GetContext(ctx, &undated, r.db.Rebind(query.sql), query.args...); err != nil {
		return false, false, err
	}
	return dated, undated, nil
}
