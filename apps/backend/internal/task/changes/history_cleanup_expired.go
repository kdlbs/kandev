package changes

import "context"

// CleanupExpired removes owned Git archive refs and reclaims source storage
// for previously expired history receipts. Pending receipts remain durable
// when an archive operation fails.
func (s *HistoryService) CleanupExpired(ctx context.Context) error {
	if s == nil || s.repository == nil || s.store == nil || !s.store.Enabled() {
		return nil
	}
	result := HistoryCleanupResult{}
	return s.cleanupOwnedRefs(ctx, &result)
}
