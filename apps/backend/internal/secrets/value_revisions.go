package secrets

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/db"
)

// MissingValueRevision is the revision of a secret ID that does not exist.
const MissingValueRevision = "missing"

// ValueRevisionReader reports a revision for each secret value without
// decrypting it. Every value write stores a fresh nonce, so the revision
// changes on a value write and stays the same on a rename or policy change.
type ValueRevisionReader interface {
	ValueRevisions(ctx context.Context, ids []string) (map[string]string, error)
}

// valueRevisionFromNonce derives the transient revision of one stored value.
// Every value write stores a fresh nonce, so the revision changes on a value
// write and stays the same on a rename or policy change.
func valueRevisionFromNonce(nonce []byte) string {
	sum := sha256.Sum256(nonce)
	return hex.EncodeToString(sum[:])
}

// ValueRevisions returns hex(SHA-256(nonce)) per secret ID, across owner
// kinds, and MissingValueRevision for an absent ID.
func (s *sqliteStore) ValueRevisions(ctx context.Context, ids []string) (map[string]string, error) {
	revisions := make(map[string]string, len(ids))
	for _, id := range ids {
		revisions[id] = MissingValueRevision
	}
	if len(ids) == 0 {
		return revisions, nil
	}
	query, args, err := sqlx.In(`SELECT id, nonce FROM secrets WHERE id IN (?)`, ids)
	if err != nil {
		return nil, fmt.Errorf("build secret revision query: %w", err)
	}
	rows, err := db.QueryerFor(ctx, s.ro).QueryContext(ctx, s.ro.Rebind(query), args...)
	if err != nil {
		return nil, fmt.Errorf("read secret revisions: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id string
		var nonce []byte
		if err := rows.Scan(&id, &nonce); err != nil {
			return nil, fmt.Errorf("scan secret revision: %w", err)
		}
		revisions[id] = valueRevisionFromNonce(nonce)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read secret revisions: %w", err)
	}
	return revisions, nil
}
