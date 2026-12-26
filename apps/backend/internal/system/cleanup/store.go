package cleanup

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"
)

const (
	settingsKey              = "database_cleanup"
	previewManifestKeyPrefix = "database_cleanup_preview_"
	recordVersion            = 1
)

var errManifestInvalid = errors.New("manifest_invalid")

type record struct {
	Version    int            `json:"version"`
	Operation  *Operation     `json:"operation,omitempty"`
	ActiveRun  *Run           `json:"active_run,omitempty"`
	LastRun    *Run           `json:"last_run,omitempty"`
	RunHistory []RunView      `json:"run_history,omitempty"`
	Revision   int64          `json:"revision,omitempty"`
	Schedule   *ScheduleState `json:"schedule,omitempty"`
	Adoption   *AdoptionState `json:"adoption,omitempty"`
	// GenerationFailure marks a failed durable generation advance so the next
	// boot cannot trust the previous sidecar value.
	GenerationFailure bool `json:"generation_failure,omitempty"`
	// ManifestDisposals retains preview IDs whose delete failed during run
	// settlement so the worker can retry disposal without repeating cleanup.
	ManifestDisposals []string `json:"manifest_disposals,omitempty"`
}

func defaultRecord() record {
	return record{Version: recordVersion}
}

type queryerContextWithRebind interface {
	sqlx.QueryerContext
	Rebind(string) string
}

func readRecord(ctx context.Context, q queryerContextWithRebind) (record, error) {
	var raw string
	err := sqlx.GetContext(ctx, q, &raw, q.Rebind(`SELECT value FROM settings WHERE key=?`), settingsKey)
	if errors.Is(err, sql.ErrNoRows) {
		return defaultRecord(), nil
	}
	if err != nil {
		return record{}, err
	}
	var r record
	if err := json.Unmarshal([]byte(raw), &r); err != nil {
		return record{}, errors.New("invalid_stored_state")
	}
	if r.Version != recordVersion {
		return record{}, errors.New("invalid_stored_state")
	}
	if r.Operation != nil && r.Operation.ID == "" {
		return record{}, errors.New("invalid_stored_state")
	}
	return r, nil
}

func writeRecord(ctx context.Context, tx *sqlx.Tx, r record) error {
	encoded, err := json.Marshal(r)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, tx.Rebind(`INSERT INTO settings(key,value,updated_at) VALUES(?,?,CURRENT_TIMESTAMP)
		ON CONFLICT(key) DO UPDATE SET value=excluded.value,updated_at=excluded.updated_at`), settingsKey, string(encoded))
	return err
}

func (s *Service) change(ctx context.Context, fn func(*record, *sqlx.Tx) error) (record, error) {
	if !s.supported() {
		return record{}, errors.New(errorCodeUnsupported)
	}
	tx, err := s.pool.Writer().BeginTxx(ctx, nil)
	if err != nil {
		return record{}, err
	}
	defer func() { _ = tx.Rollback() }()
	initial, err := json.Marshal(defaultRecord())
	if err != nil {
		return record{}, err
	}
	if _, err := tx.ExecContext(ctx, tx.Rebind(`
		INSERT INTO settings(key,value,updated_at) VALUES(?, ?, CURRENT_TIMESTAMP)
		ON CONFLICT(key) DO UPDATE SET updated_at=updated_at`), settingsKey, string(initial)); err != nil {
		return record{}, err
	}
	r, err := readRecord(ctx, tx)
	if err != nil {
		return r, err
	}
	if err := fn(&r, tx); err != nil {
		return r, err
	}
	if err := writeRecord(ctx, tx, r); err != nil {
		return r, err
	}
	return r, tx.Commit()
}

func previewManifestKey(previewID string) string {
	return previewManifestKeyPrefix + previewID
}

func previewManifestPageKeyPrefix(previewID string) string {
	return previewManifestKey(previewID) + ":page:"
}

func previewManifestPageKey(previewID string, index int) string {
	return fmt.Sprintf("%s%06d", previewManifestPageKeyPrefix(previewID), index)
}

// readManifestHeaderTx reads only the bounded manifest header. Individual
// pages live in sibling settings rows.
func readManifestHeaderTx(ctx context.Context, tx queryerContextWithRebind, previewID string) (*Manifest, error) {
	var raw string
	err := sqlx.GetContext(ctx, tx, &raw, tx.Rebind(`SELECT value FROM settings WHERE key=?`), previewManifestKey(previewID))
	if errors.Is(err, sql.ErrNoRows) {
		return &Manifest{Version: recordVersion, PreviewID: previewID}, nil
	}
	if err != nil {
		return nil, err
	}
	var manifest Manifest
	if err := json.Unmarshal([]byte(raw), &manifest); err != nil {
		return nil, errors.New("invalid_preview_manifest")
	}
	if manifest.Version != recordVersion || manifest.PreviewID != previewID || len(manifest.Pages) > 0 {
		return nil, errors.New("invalid_preview_manifest")
	}
	return &manifest, nil
}

func ensureManifestHeaderTx(
	ctx context.Context,
	tx *sqlx.Tx,
	previewID, selectionDigest string,
	generation uint64,
	createdAt time.Time,
) (*Manifest, error) {
	manifest, err := readManifestHeaderTx(ctx, tx, previewID)
	if err != nil {
		return nil, err
	}
	if manifest.SelectionDigest != "" {
		return manifest, nil
	}
	manifest.Version = recordVersion
	manifest.PreviewID = previewID
	manifest.SelectionDigest = selectionDigest
	manifest.Generation = generation
	manifest.CreatedAt = createdAt
	manifest.PageCount = 0
	manifest.Digest = ""
	if err := writeManifestHeaderTx(ctx, tx, manifest); err != nil {
		return nil, err
	}
	return manifest, nil
}

func writeManifestHeaderTx(ctx context.Context, tx *sqlx.Tx, manifest *Manifest) error {
	manifest.Version = recordVersion
	manifest.Pages = nil
	encoded, err := json.Marshal(manifest)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, tx.Rebind(`INSERT INTO settings(key,value,updated_at) VALUES(?,?,CURRENT_TIMESTAMP)
		ON CONFLICT(key) DO UPDATE SET value=excluded.value,updated_at=excluded.updated_at`),
		previewManifestKey(manifest.PreviewID), string(encoded))
	return err
}

// appendManifestPageTx persists one homogeneous page and updates only the
// small hash-chain header.
func appendManifestPageTx(
	ctx context.Context,
	tx *sqlx.Tx,
	previewID, category string,
	items []CandidateItem,
) (ManifestPage, *Manifest, error) {
	if category == "" || len(items) == 0 {
		return ManifestPage{}, nil, errors.New("invalid_manifest_page")
	}
	for _, item := range items {
		if item.Category != category || item.Key == "" || item.Owner == "" {
			return ManifestPage{}, nil, errors.New("invalid_manifest_page")
		}
	}
	header, err := readManifestHeaderTx(ctx, tx, previewID)
	if err != nil {
		return ManifestPage{}, nil, err
	}
	if header.SelectionDigest == "" {
		return ManifestPage{}, nil, errors.New("missing_manifest_header")
	}
	index := header.PageCount
	digest := manifestPageDigest(category, items)
	chain := manifestChainDigest(header.Digest, digest)
	page := ManifestPage{
		Index: index, Category: category, Items: append([]CandidateItem(nil), items...),
		Digest: digest, ChainDigest: chain,
	}
	encoded, err := json.Marshal(page)
	if err != nil {
		return ManifestPage{}, nil, err
	}
	_, err = tx.ExecContext(ctx, tx.Rebind(`INSERT INTO settings(key,value,updated_at) VALUES(?,?,CURRENT_TIMESTAMP)
		ON CONFLICT(key) DO UPDATE SET value=excluded.value,updated_at=excluded.updated_at`),
		previewManifestPageKey(previewID, index), string(encoded))
	if err != nil {
		return ManifestPage{}, nil, err
	}
	header.PageCount = index + 1
	header.Digest = chain
	if err := writeManifestHeaderTx(ctx, tx, header); err != nil {
		return ManifestPage{}, nil, err
	}
	return page, header, nil
}

func readManifestPageTx(ctx context.Context, tx queryerContextWithRebind, previewID string, index int) (*ManifestPage, error) {
	var raw string
	err := sqlx.GetContext(ctx, tx, &raw, tx.Rebind(`SELECT value FROM settings WHERE key=?`), previewManifestPageKey(previewID, index))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errors.New("missing_manifest_page")
	}
	if err != nil {
		return nil, err
	}
	var page ManifestPage
	if err := json.Unmarshal([]byte(raw), &page); err != nil {
		return nil, errors.New("invalid_preview_manifest")
	}
	if page.Index != index || page.Category == "" || len(page.Items) == 0 ||
		page.Digest != manifestPageDigest(page.Category, page.Items) {
		return nil, errors.New("invalid_preview_manifest")
	}
	for _, item := range page.Items {
		if item.Category != page.Category {
			return nil, errors.New("invalid_preview_manifest")
		}
	}
	return &page, nil
}

func verifyManifestIntegrityTx(ctx context.Context, tx *sqlx.Tx, previewID string, header *Manifest) error {
	if header == nil {
		return errManifestInvalid
	}
	chain := ""
	for index := 0; index < header.PageCount; index++ {
		page, err := readManifestPageTx(ctx, tx, previewID, index)
		if err != nil {
			return err
		}
		expected := manifestChainDigest(chain, page.Digest)
		if page.ChainDigest != expected {
			return errManifestInvalid
		}
		chain = expected
	}
	if chain != header.Digest {
		return errManifestInvalid
	}
	return nil
}

func loadManifestPagesTx(ctx context.Context, tx queryerContextWithRebind, previewID string, header *Manifest) ([]ManifestPage, error) {
	if header == nil || header.PageCount <= 0 {
		return nil, nil
	}
	pages := make([]ManifestPage, 0, header.PageCount)
	for index := 0; index < header.PageCount; index++ {
		page, err := readManifestPageTx(ctx, tx, previewID, index)
		if err != nil {
			return nil, err
		}
		pages = append(pages, *page)
	}
	return pages, nil
}

func readManifestTx(ctx context.Context, tx *sqlx.Tx, previewID string) (*Manifest, error) {
	header, err := readManifestHeaderTx(ctx, tx, previewID)
	if err != nil {
		return nil, err
	}
	pages, err := loadManifestPagesTx(ctx, tx, previewID, header)
	if err != nil {
		return nil, err
	}
	header.Pages = pages
	return header, nil
}

func deleteManifestTx(ctx context.Context, tx *sqlx.Tx, previewID string) error {
	if previewID == "" {
		return nil
	}
	_, err := tx.ExecContext(ctx, tx.Rebind(`DELETE FROM settings WHERE key=? OR key LIKE ?`),
		previewManifestKey(previewID), previewManifestPageKeyPrefix(previewID)+"%")
	return err
}

func disposeManifestTx(ctx context.Context, r *record, tx *sqlx.Tx, previewID string) {
	if previewID == "" {
		return
	}
	if err := deleteManifestTx(ctx, tx, previewID); err != nil {
		r.ManifestDisposals = appendUniqueManifestID(r.ManifestDisposals, previewID)
		return
	}
	r.ManifestDisposals = removeManifestID(r.ManifestDisposals, previewID)
}

func appendUniqueManifestID(ids []string, id string) []string {
	for _, existing := range ids {
		if existing == id {
			return ids
		}
	}
	return append(ids, id)
}

func removeManifestID(ids []string, id string) []string {
	if len(ids) == 0 {
		return ids
	}
	out := ids[:0]
	for _, existing := range ids {
		if existing != id {
			out = append(out, existing)
		}
	}
	return out
}

func (s *Service) retryManifestDisposals(ctx context.Context) error {
	r, err := readRecord(ctx, s.pool.Reader())
	if err != nil {
		return err
	}
	if len(r.ManifestDisposals) == 0 {
		return nil
	}
	_, err = s.change(ctx, func(r *record, tx *sqlx.Tx) error {
		if len(r.ManifestDisposals) == 0 {
			return nil
		}
		remaining := make([]string, 0, len(r.ManifestDisposals))
		for _, id := range r.ManifestDisposals {
			if id == "" {
				continue
			}
			if deleteErr := deleteManifestTx(ctx, tx, id); deleteErr != nil {
				remaining = append(remaining, id)
			}
		}
		r.ManifestDisposals = remaining
		return nil
	})
	return err
}

func (s *Service) now() time.Time {
	if s.opts.Now != nil {
		return s.opts.Now().UTC()
	}
	return time.Now().UTC()
}
