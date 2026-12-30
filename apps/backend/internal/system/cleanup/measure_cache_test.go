package cleanup

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/system/database"
)

type cancelAwareDatabase struct {
	DatabaseProvider
	reusable int64
}

func (cancelAwareDatabase) Generation() uint64 { return 1 }

func (d cancelAwareDatabase) StatsContext(ctx context.Context) (database.Stats, error) {
	if err := ctx.Err(); err != nil {
		return database.Stats{}, err
	}
	return database.Stats{Driver: "sqlite", PageSize: 4096, ReusableBytes: &d.reusable}, nil
}

func TestCancelledStorageMeasurementIsNotCached(t *testing.T) {
	service := &Service{opts: Options{
		Database: cancelAwareDatabase{reusable: 42}, StorageCacheTTL: defaultStorageCachePeriod,
	}}
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	require.Nil(t, service.storageStatus(cancelled, true).ReusableBytes)

	status := service.storageStatus(t.Context(), true)
	require.NotNil(t, status.ReusableBytes)
	require.Equal(t, int64(42), *status.ReusableBytes)
}
