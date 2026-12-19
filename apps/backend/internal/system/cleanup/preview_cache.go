package cleanup

import (
	"context"

	"github.com/jmoiron/sqlx"
)

func (s *Service) previewSeenKeys(ctx context.Context, tx *sqlx.Tx, previewID string, header *Manifest) (map[string]struct{}, error) {
	s.previewMu.Lock()
	defer s.previewMu.Unlock()
	if seen, ok := s.previewSeen[previewID]; ok {
		return seen, nil
	}
	seen := map[string]struct{}{}
	if header != nil && header.PageCount > 0 {
		pages, err := loadManifestPagesTx(ctx, tx, previewID, header)
		if err != nil {
			return nil, err
		}
		for _, page := range pages {
			for _, item := range page.Items {
				seen[item.Category+"\x00"+item.Key] = struct{}{}
			}
		}
	}
	if s.previewSeen == nil {
		s.previewSeen = map[string]map[string]struct{}{}
	}
	s.previewSeen[previewID] = seen
	return seen, nil
}

func (s *Service) rememberPreviewSeen(previewID string, items []CandidateItem) {
	if len(items) == 0 {
		return
	}
	s.previewMu.Lock()
	defer s.previewMu.Unlock()
	seen, ok := s.previewSeen[previewID]
	if !ok {
		return
	}
	for _, item := range items {
		seen[item.Category+"\x00"+item.Key] = struct{}{}
	}
}

func (s *Service) forgetPreview(previewID string) {
	if previewID == "" {
		return
	}
	s.previewMu.Lock()
	defer s.previewMu.Unlock()
	delete(s.previewSeen, previewID)
}
