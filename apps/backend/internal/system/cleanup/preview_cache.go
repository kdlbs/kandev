package cleanup

import (
	"context"

	"github.com/jmoiron/sqlx"
)

// ensurePreviewSeen rebuilds the deduplication keys from immutable manifest
// pages outside the writer transaction, then caches them only while the
// observed manifest still matches the running operation.
func (s *Service) ensurePreviewSeen(ctx context.Context, op *Operation) error {
	if op == nil || op.ID == "" || s.previewSeenCached(op.ID) {
		return nil
	}
	reader := s.pool.Reader()
	header, err := readManifestHeaderTx(ctx, reader, op.ID)
	if err != nil || !previewSeenHeaderMatches(header, op) {
		return err
	}
	pages, err := loadManifestPagesTx(ctx, reader, op.ID, header)
	if err != nil {
		return err
	}
	seen, err := previewSeenFromPages(pages, header, op.ManifestDigest)
	if err != nil || seen == nil {
		return err
	}
	s.cachePreviewSeen(op.ID, seen)
	return nil
}

func (s *Service) previewSeenCached(previewID string) bool {
	s.previewMu.Lock()
	defer s.previewMu.Unlock()
	_, cached := s.previewSeen[previewID]
	return cached
}

func previewSeenHeaderMatches(header *Manifest, op *Operation) bool {
	return header.SelectionDigest != "" &&
		header.SelectionDigest == op.SelectionDigest &&
		header.Generation == op.Generation
}

func previewSeenFromPages(pages []ManifestPage, header *Manifest, manifestDigest string) (map[string]struct{}, error) {
	seen := map[string]struct{}{}
	chain := ""
	for index := range pages {
		page := &pages[index]
		expected := manifestChainDigest(chain, page.Digest)
		if page.ChainDigest != expected {
			return nil, errManifestInvalid
		}
		chain = expected
		for _, item := range page.Items {
			seen[item.Category+"\x00"+item.Key] = struct{}{}
		}
	}
	if chain != header.Digest || header.Digest != manifestDigest {
		return nil, nil
	}
	return seen, nil
}

func (s *Service) cachePreviewSeen(previewID string, seen map[string]struct{}) {
	s.previewMu.Lock()
	defer s.previewMu.Unlock()
	if s.previewSeen == nil {
		s.previewSeen = map[string]map[string]struct{}{}
	}
	if _, exists := s.previewSeen[previewID]; !exists {
		s.previewSeen[previewID] = seen
	}
}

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
