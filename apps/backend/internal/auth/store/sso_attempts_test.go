package store

import (
	"context"
	"testing"
	"time"
)

func seedSSOAttemptBinding(t *testing.T, s *Store) {
	t.Helper()
	if _, err := s.db.Exec(`UPDATE auth_sso_mode SET mode = 'active' WHERE id = 1`); err != nil {
		t.Fatalf("activate SSO mode: %v", err)
	}
	now := time.Now().UTC()
	if _, err := s.db.Exec(s.db.Rebind(`INSERT INTO auth_sso_bindings
		(id, plugin_id, provider_id, issuer, authorization_endpoint, canonical_origin, client_id,
		 group_claim, default_role, admission_domains_json, admission_groups_json, role_rules_json,
		 trust_unverified_email, sync_role, client_secret_ref, org_id, scope_kind, package_digest,
		 revision, enabled, created_at, updated_at)
		VALUES ('binding-attempts', 'plugin-attempts', 'provider-attempts', 'https://idp.example',
			'https://idp.example/auth', 'https://kandev.example', 'client-attempts', 'groups', 'member',
			'["example.com"]', '[]', '[]', 0, 0, 'secret-ref', '', 'instance', 'package-digest',
			1, TRUE, ?, ?)`), now, now); err != nil {
		t.Fatalf("seed attempt binding: %v", err)
	}
	if _, err := s.db.Exec(s.db.Rebind(`INSERT INTO auth_sso_binding_revisions
		(binding_id, revision, config_sha256, approved_digest, slot_revision, created_at)
		VALUES ('binding-attempts', 1, 'config-digest', 'approved-digest', 'slot-1', ?)`), now); err != nil {
		t.Fatalf("seed attempt binding revision: %v", err)
	}
}

func TestCreateSSOAttemptKeepsNewestAcceptedStartSequence(t *testing.T) {
	s := newLatestTestStore(t)
	seedSSOAttemptBinding(t, s)
	now := time.Now().UTC()
	ctx := context.Background()
	attempt := func(browser, id string, sequence int64) *SSOAttempt {
		return &SSOAttempt{
			ID: id, BindingID: "binding-attempts", StateSHA256: "state-" + id, BrowserSHA256: browser,
			Intent: SSOAttemptSignIn, BindingRevision: 1, PackageDigest: "package-digest",
			RuntimeGeneration: 1, Nonce: "nonce-" + id, ExpiresAt: now.Add(time.Minute),
			AnonymousMarker: browser, StartSequence: sequence,
		}
	}
	readAttempts := func(browser string) []struct {
		ID            string `db:"id"`
		Status        string `db:"status"`
		StartSequence int64  `db:"start_sequence"`
	} {
		t.Helper()
		var rows []struct {
			ID            string `db:"id"`
			Status        string `db:"status"`
			StartSequence int64  `db:"start_sequence"`
		}
		if err := s.db.Select(&rows, s.db.Rebind(`SELECT id, status, start_sequence FROM auth_sso_attempts
			WHERE browser_sha256 = ? ORDER BY start_sequence`), browser); err != nil {
			t.Fatalf("read attempts: %v", err)
		}
		return rows
	}

	// A late older Start cannot retire an already accepted newer attempt.
	if err := s.CreateSSOAttempt(ctx, attempt("browser-1", "newer", 2), now); err != nil {
		t.Fatalf("create newer attempt: %v", err)
	}
	if err := s.CreateSSOAttempt(ctx, attempt("browser-1", "older", 1), now); err != nil {
		t.Fatalf("create late older attempt: %v", err)
	}
	if rows := readAttempts("browser-1"); len(rows) != 2 || rows[0].ID != "older" || rows[0].Status != ssoAttemptStatusExpired ||
		rows[1].ID != "newer" || rows[1].Status != ssoAttemptStatusPending {
		t.Fatalf("attempts = %+v, want older expired and newer pending", rows)
	}

	// A newer Start retires only strictly older pending attempts.
	if err := s.CreateSSOAttempt(ctx, attempt("browser-2", "older-b2", 1), now); err != nil {
		t.Fatalf("create older attempt: %v", err)
	}
	if err := s.CreateSSOAttempt(ctx, attempt("browser-2", "newer-b2", 2), now); err != nil {
		t.Fatalf("create newer attempt: %v", err)
	}
	if rows := readAttempts("browser-2"); len(rows) != 2 || rows[0].ID != "older-b2" || rows[0].Status != ssoAttemptStatusExpired ||
		rows[1].ID != "newer-b2" || rows[1].Status != ssoAttemptStatusPending {
		t.Fatalf("attempts = %+v, want older expired and newer pending", rows)
	}
}
