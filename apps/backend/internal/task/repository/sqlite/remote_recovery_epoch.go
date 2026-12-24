package sqlite

import (
	"context"
	"strconv"
)

// ReserveRemoteRecoveryGeneration advances the generation shared by all
// controllers using this database, including after a backward clock adjustment.
func (r *Repository) ReserveRemoteRecoveryGeneration(ctx context.Context, floor uint64) (uint64, error) {
	const query = `
		INSERT INTO kandev_meta (key, value) VALUES ('remote_recovery_generation', CAST(? AS TEXT))
		ON CONFLICT (key) DO UPDATE SET value = CASE
			WHEN CAST(kandev_meta.value AS BIGINT) >= CAST(excluded.value AS BIGINT)
			THEN CAST(CAST(kandev_meta.value AS BIGINT) + 1 AS TEXT)
			ELSE excluded.value
		END
		RETURNING CAST(value AS BIGINT)`
	var generation uint64
	err := r.db.QueryRowContext(ctx, r.db.Rebind(query), strconv.FormatUint(floor, 10)).Scan(&generation)
	return generation, err
}
