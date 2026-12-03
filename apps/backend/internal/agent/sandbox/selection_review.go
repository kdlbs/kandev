package sandbox

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

func resolvedReviewDigest(resolved *Resolved) (string, error) {
	raw, err := json.Marshal(resolved)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

func (s *Service) validateReviewedSelection(ctx context.Context, selection SelectionContext, resolved *Resolved) error {
	if selection.RestartReview == nil {
		return nil
	}
	identity, err := s.operator(ctx)
	if err != nil {
		return err
	}
	if identity.OrgID != selection.OrgID {
		return ErrAuthority
	}
	digest, err := resolvedReviewDigest(resolved)
	if err != nil {
		return err
	}
	if resolved == nil || digest != selection.RestartReview.SelectionDigest {
		return ErrConflict
	}
	return nil
}
