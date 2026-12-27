---
id: "02-prepare"
specification_version: 1
title: "Offline preparation and recovery"
status: done
wave: 2
depends_on: ["01-ordinary"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AUTH-ROLLBACK-002
acceptance_criteria:
  - AC-AUTH-ROLLBACK-002.1
  - AC-AUTH-ROLLBACK-002.2
  - AC-AUTH-ROLLBACK-002.3
system_design:
  - ../../specs/auth/system-design/sso-binary-rollback.md
---

# Task 02: Offline preparation and recovery

## Summary

Prepare both schemas atomically and retain legacy sessions. Support diagnosed forward recovery and staged controls.

## In scope

Own the prepared and recovery profiles after parent coordination. Separate 04 atomic 1/1 to 3/2 from 05 optional 2/2 to 3/2. Own explicit prepared setup for draft, approval and isolated active service fixtures, including browser seeds. Coordinate Team SSO 005.1 and 006.3/.5/.6 documentation with parent before shared edits. Preserve original receipts. Validate strict reports for both orders together with 01 ordinary expectations.

Implement launcher inspection, acknowledgement, transaction and retry. Document offline prerequisites and irreversible boundary in authentication help. Coordinate shared fixture and marker changes with parent before edits. Update strict comparators and verifier together for approved cases only.

## Out of scope

Activation, deployment, external adapter work and uncoordinated edits to shared Team SSO contracts.

## Acceptance criteria

1. Verified offline restore and operator-target confirmation precede every mutation. No partial new pair survives any injected failure.
2. Known expanded inputs converge without lost records. Unknown states fail closed.
3. Prepared control flows preserve legacy login and managed security.

## ASCII UI preview

UI-01. Settings on desktop and phone, eligible local operator in legacy mode.
Reuse existing layouts, labels and focus behavior. No new preparation control.

```text
Unprepared                     Prepared
Settings                       Settings > Single sign-on
  Security                       [Create draft]
  (no SSO entry)                 Policy  [Save draft]
Direct link > Access denied      Reload > Draft (disabled)
  [Back to settings]             Failed save > Error + edits
```

Phone uses the existing settings list then a single scrolling page with wrapped fields and a reachable back action. Desktop retains its sidebar. Never flash the editor on denied or loading states.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/backendapp/sso_binary_process_test.go",
    "apps/backend/internal/backendapp/sso_binary_rollback_test.go",
    "apps/backend/internal/auth/httpapi/sso_browser_test.go",
    "apps/backend/internal/auth/service_sso_authority_mutation_test.go",
    "apps/backend/internal/auth/service_sso_database_lifecycle_test.go",
    "apps/backend/internal/auth/service_sso_link_authority_test.go",
    "apps/backend/internal/auth/service_sso_login_generation_test.go",
    "apps/backend/internal/auth/service_sso_policy_recovery_test.go",
    "apps/backend/internal/auth/service_sso_recovery_test.go",
    "apps/backend/internal/auth/service_sso_v2_test.go",
    "apps/backend/internal/auth/service_test.go",
    "apps/backend/internal/auth/store/sso_attempts_test.go",
    "apps/backend/internal/auth/store/store.go",
    "apps/backend/internal/backendapp/auth_test.go",
    "apps/backend/internal/backendapp/boot_state_sso_active_test.go",
    "apps/backend/internal/backendapp/orgunits.go",
    "apps/backend/internal/backendapp/sso_account_lifecycle_test.go",
    "apps/backend/internal/backendapp/sso_refresh_test.go",
    "apps/backend/internal/backendapp/sso_unit_grants_test.go",
    "apps/backend/internal/db/sqlguard/exemptions.json",
    "apps/backend/internal/orgunit/sso_grants_projection_test.go",
    "apps/backend/internal/auth/store/sso_schema_validation.go",
    "apps/backend/internal/db/schema.go",
    "apps/backend/internal/auth/store/schema.go",
    "apps/backend/internal/db/schema_checks.go",
    "apps/backend/internal/backendapp/services.go",
    "apps/backend/internal/backendapp/sso_upgrade_prepared_test.go",
    "apps/web/e2e/fixtures/team-sso.ts",
    "apps/web/lib/api/domains/org-units-api.ts",
    "apps/backend/internal/orgunit/sso_grants_checks_test.go",
    "apps/backend/internal/auth/httpapi/sso_control_test.go",
    "apps/backend/internal/auth/service_sso_controls_test.go",
    "apps/backend/internal/launcher/maintenance_sso_backup.go",
    "apps/backend/internal/launcher/maintenance_sso_digest.go",
    "apps/backend/internal/launcher/maintenance_sso_postgres.go",
    "apps/backend/internal/launcher/maintenance_sso_interrupt_test.go",
    "apps/backend/internal/auth/store/sso_schema.go",
    "apps/backend/internal/orgunit/sso_grants_schema.go",
    "apps/backend/internal/orgunit/sso_grants_checks.go",
    "apps/backend/internal/auth/store/sso_schema_test.go",
    "apps/backend/internal/orgunit/sso_grants_test.go",
    "apps/backend/internal/auth/service_sso_access.go",
    "apps/backend/internal/auth/offline_recovery.go",
    "apps/backend/internal/auth/service_sso_controls.go",
    "apps/backend/internal/auth/service_sso_cleanup.go",
    "apps/backend/internal/auth/service_sso_refresh.go",
    "apps/backend/internal/auth/store/sso_links.go",
    "apps/backend/internal/auth/store/sso_bindings.go",
    "apps/backend/internal/auth/store/sso_attempts.go",
    "apps/backend/internal/auth/store/sso_refresh.go",
    "apps/backend/internal/orgunit/sso_grants.go",
    "apps/backend/internal/orgunit/unit_member_access.go",
    "apps/backend/internal/orgunit/sso_rule_targets.go",
    "apps/backend/internal/backendapp/auth.go",
    "apps/web/e2e/tests/auth/team-sso.spec.ts",
    "apps/web/e2e/tests/auth/mobile-team-sso.spec.ts",
    "apps/backend/internal/backendapp/sso_access_ui_browser_fixture_test.go",
    "apps/web/components/settings/sso/sso-settings.tsx",
    "apps/backend/internal/launcher/maintenance_auth_recovery_run.go",
    "apps/backend/internal/launcher/maintenance_auth_recovery.go",
    "apps/backend/internal/launcher/maintenance_sso.go",
    "apps/backend/internal/launcher/maintenance_sso_identity_unix.go",
    "apps/backend/internal/launcher/maintenance_sso_identity_windows.go",
    "apps/backend/internal/launcher/maintenance_sso_identity_test.go",
    "apps/backend/internal/launcher/maintenance_sso_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_comparison_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_order02_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_order03_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_order04_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_order04_runner_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_order05_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_order05_runner_test.go",
    "docs/public/authentication.md",
    "docs/plans/team-sso/plan.md",
    "docs/specs/auth/requirements/team-sso.md",
    "docs/specs/auth/system-design/team-sso.md",
    ".github/scripts/sso-test-results.py",
    ".github/scripts/sso_test_results_test.py",
    "apps/backend/internal/orgunit/store.go",
    "apps/backend/internal/launcher/backup_sqlite.go",
    "apps/backend/internal/backendapp/auth_plugin_bridge_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_harness_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_control_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_cells_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_ordinary_profiles_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_snapshot_test.go"
  ],
  "scenarios": [
    {
      "id": "atomic",
      "ac": [
        "AC-AUTH-ROLLBACK-002.1"
      ],
      "setup": "SQLite and PostgreSQL 16, fresh and populated legacy across auth off without tenancy and local or old plugin with tenancy off/on. Include inactive adapter. Quiesced initialized database with preserved credentials. Verify backup and restore first.",
      "action": "Inspect, omit confirmation, contend, cancel, fail after each DDL family and marker write, kill before commit, then lose acknowledgement after commit and repeat concurrently.",
      "expected": "Compare exact precommit snapshots and original cookie and PAT access. Retry commits one validated 3/2, no mode, session, role or existing row changes. Capture redacted command results and locks.",
      "check": "TestSSOPrepareAtomic",
      "owner": "02-prepare",
      "surfaces": []
    },
    {
      "id": "recovery",
      "ac": [
        "AC-AUTH-ROLLBACK-002.2"
      ],
      "setup": "Both engines with each design pair, populated active and legacy predecessors, suspended writes, retained targets and malformed variants.",
      "action": "Without booting first, inspect and repair interrupted legacy 2/absent, 3/absent, 2/1, 3/1 and 1/2 twice, including absent base unit tables. Prepare valid 2/2 and retry 3/2. Try active or unknown modes on each pair. Mutate singleton, index, FK, check, default, column count and marker independently.",
      "expected": "After verified backup only supported legacy inputs advance. 2/2 gains only coverage and auth marker. 3/2 retry makes no changes. Preserve drafts, fences, grants, links and sessions. Active, unknown and malformed inputs reject startup and writes unchanged. Keep expiry, stale coverage and revocation tests in isolated active fixtures.",
      "check": "TestSSOPrepareRecovery",
      "owner": "02-prepare",
      "surfaces": []
    },
    {
      "id": "draft",
      "ac": [
        "AC-AUTH-ROLLBACK-002.3"
      ],
      "setup": "Prepared legacy on both engines, eligible operator, mapped administrator and stale editor.",
      "action": "Create disabled draft, save and reload, fail stale save, retry after refresh, restart with old cookie and delete an unused draft target. Attempt unauthorized changes.",
      "expected": "Only local operator saves. Callback and draft persist, stale error retains edits, removed target cannot be approved. No new reach, deletion hold, invalidation or login switch.",
      "check": "TestSSOPrepareRecovery and @rollback-prepared",
      "owner": "02-prepare",
      "surfaces": [
        "desktop/draft",
        "phone/draft",
        "desktop/stale",
        "phone/stale"
      ]
    },
    {
      "id": "backup",
      "ac": [
        "AC-AUTH-ROLLBACK-002.1",
        "AC-AUTH-ROLLBACK-002.2"
      ],
      "setup": "Both engines, stopped legacy targets, distinct wrong target, private snapshots and isolated restore destinations.",
      "action": "Try app-only authority, wrong owner, swapped identity, missing, corrupt and stale backups, failed restore and post-check drift. Rehearse offline recovery using the matching host and assets, including a split profile and later writes.",
      "expected": "No mutation on refusal. Compare restored schema, row digests, credentials and access before allowing preparation. Quarantine originals, prevent overwrite of newer writes and retain redacted identity and verification receipt. No restore in binary proof.",
      "check": "TestSSOPrepareBackup and TestSSOPrepareFileIdentity",
      "owner": "02-prepare",
      "surfaces": []
    },
    {
      "id": "reports",
      "ac": [
        "AC-AUTH-ROLLBACK-002.1",
        "AC-AUTH-ROLLBACK-002.2"
      ],
      "setup": "Prior and control fixtures for 01 through 05 on both engines with isolated reports per order.",
      "action": "Run ordinary and explicit prepared comparisons. Inject incorrect markers, missing and duplicate cells, skipped cases, wrong mode, outer revision, file, row, constraint and index deltas.",
      "expected": "Accept only exact per-profile checkpoints and expected runs. Reject each mutation, including a valid marker from the wrong phase. Preserve prior reports separately.",
      "check": "TestSSOUpgradeCompatibility, TestSSOUpgradeComparatorRejectsUnapprovedDifferences and sso_test_results_test.py",
      "owner": "02-prepare",
      "surfaces": []
    }
  ]
}
```

## Verification

Run from the root with private disposable databases. Require named cases on both engines without skips. Keep per-scenario logs, input hashes and sanitized observations under ~/.cache/kdev-control/runs/. Compare expected outcomes above and retain first failure and retry separately.

```bash
set -euo pipefail
test -n "$KANDEV_TEST_POSTGRES_DSN"
(cd apps/backend/internal/launcher && GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go test -c -o "${TMPDIR:-/tmp}/identity.exe" maintenance_sso_identity_windows.go maintenance_sso_identity_test.go)
test -n "$KANDEV_TEST_POSTGRES_MAINTENANCE_DSN"
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -v -run 'Test(SSOPrepare|SSOOrder|SSOUpgradeComparator|SSOCandidateSchema)' ./internal/launcher ./internal/backendapp)
(cd apps/backend && go test -race -trimpath -tags fts5 -count=1 -run '^TestSSOPrepareAtomic$' ./internal/launcher)
python3 .github/scripts/sso_test_results_test.py
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec playwright install chromium)
make -C apps/backend build-dev e2e-plugin-package build-e2e-sso-fixture
make build-web-e2e
(cd apps/web && pnpm e2e:raw --project=auth e2e/tests/auth/team-sso.spec.ts --grep '@rollback-|@sso05-policy' --retries=0)
(cd apps/web && pnpm e2e:raw --project=mobile-chrome e2e/tests/auth/mobile-team-sso.spec.ts --grep '@rollback-|@sso05-policy' --retries=0)
git diff --check
```

Set KANDEV_SSO_UPGRADE_CANDIDATE_REVISION to the full HEAD SHA with the harness suffix -dirty for a modified checkout. Use separate disposable clusters for application-role restore tests and historical fixture imports that require PostgreSQL maintenance privileges. Run the following integrated check once per order 01 through 05 with its pinned prior revision, matching source and editor overlay from the Team SSO order, a separate absolute private evidence directory and fresh report path. Require all ten cells per order. Missing fixtures block evidence. No hosted dispatch implied.

```bash
set -euo pipefail
test -n "$KANDEV_TEST_POSTGRES_DSN"
test -d "$KANDEV_SSO_UPGRADE_PRIOR_SOURCE"
test -f "$KANDEV_SSO_EDITOR_OVERLAY_FILE"
test -f "$KANDEV_SSO_EDITOR_OVERLAY_SOURCE"
test -d "$SSO_EVIDENCE_DIR"
test -n "$KANDEV_SSO_UPGRADE_REPORT"
log="$SSO_EVIDENCE_DIR/upgrade-$KANDEV_SSO_UPGRADE_ORDER.jsonl"
(cd apps/backend && go test -p=1 -parallel=1 -trimpath -tags fts5 -overlay="$KANDEV_SSO_EDITOR_OVERLAY_FILE" -timeout 120m -count=1 -json -run '^TestSSOUpgradeCompatibility$' ./internal/backendapp) > "$log"
python3 .github/scripts/sso-test-results.py verify upgrade --order "$KANDEV_SSO_UPGRADE_ORDER" --prior "$KANDEV_SSO_UPGRADE_PRIOR_REVISION" --candidate "$KANDEV_SSO_UPGRADE_CANDIDATE_REVISION" --jsonl "$log" --report "$KANDEV_SSO_UPGRADE_REPORT"
```

## Files likely touched

- `apps/backend/internal/auth/store/sso_schema.go`
- `apps/backend/internal/orgunit/sso_grants_schema.go`
- `apps/backend/internal/orgunit/sso_grants_checks.go`
- `apps/backend/internal/auth/store/sso_schema_test.go`
- `apps/backend/internal/orgunit/sso_grants_test.go`
- `apps/backend/internal/auth/service_sso_access.go`
- `apps/backend/internal/auth/service_sso_controls.go`
- `apps/backend/internal/auth/service_sso_cleanup.go`
- `apps/backend/internal/auth/service_sso_refresh.go`
- `apps/backend/internal/auth/store/sso_links.go`
- `apps/backend/internal/auth/store/sso_bindings.go`
- `apps/backend/internal/auth/store/sso_attempts.go`
- `apps/backend/internal/auth/store/sso_refresh.go`
- `apps/backend/internal/orgunit/sso_grants.go`
- `apps/backend/internal/orgunit/unit_member_access.go`
- `apps/backend/internal/orgunit/sso_rule_targets.go`
- `apps/backend/internal/backendapp/auth.go`
- `apps/backend/internal/backendapp/sso_binary_rollback_test.go`
- `apps/web/e2e/tests/auth/team-sso.spec.ts`
- `apps/web/e2e/tests/auth/mobile-team-sso.spec.ts`
- `apps/backend/internal/backendapp/sso_access_ui_browser_fixture_test.go`
- `apps/web/components/settings/sso/sso-settings.tsx`
- `apps/backend/internal/launcher/maintenance_auth_recovery_run.go`
- `apps/backend/internal/launcher/maintenance_auth_recovery.go`
- `apps/backend/internal/launcher/maintenance_sso.go`
- `apps/backend/internal/launcher/maintenance_sso_test.go`
- `apps/backend/internal/backendapp/sso_upgrade_comparison_test.go`
- `apps/backend/internal/backendapp/sso_upgrade_order02_test.go`
- `apps/backend/internal/backendapp/sso_upgrade_order03_test.go`
- `apps/backend/internal/backendapp/sso_upgrade_order04_test.go`
- `apps/backend/internal/backendapp/sso_upgrade_order04_runner_test.go`
- `apps/backend/internal/backendapp/sso_upgrade_order05_test.go`
- `apps/backend/internal/backendapp/sso_upgrade_order05_runner_test.go`
- `docs/public/authentication.md`
- `.github/scripts/sso-test-results.py`
- `.github/scripts/sso_test_results_test.py`
- `apps/backend/internal/orgunit/store.go`
- `apps/backend/internal/launcher/backup_sqlite.go`
- `apps/backend/internal/backendapp/auth_plugin_bridge_test.go`
- `apps/backend/internal/backendapp/sso_upgrade_harness_test.go`
- `apps/backend/internal/backendapp/sso_upgrade_cells_test.go`
- `apps/backend/internal/backendapp/sso_upgrade_control_test.go`
- `apps/backend/internal/backendapp/sso_upgrade_ordinary_profiles_test.go`
- `apps/backend/internal/backendapp/sso_upgrade_snapshot_test.go`

## Dependencies

01-ordinary

## Risks

A second store commit could strand the first. Compare schema and row digests after forced grant failure. Capture draft and recovery on both layouts with keyboard focus, wrapping and reachable save.

## Parallelism

sequential

## Inputs

Use the linked design, the plan's pinned revisions and the scenario inputs above.

## Results

```json
[
  {
    "id": "atomic",
    "attempt": 1,
    "verdict": "pass",
    "observed": "Both engines rolled back after auth and grant changes, cancellation and process exit. Retry committed once. CLI rejected mismatched confirmation and repeated preparation kept one backup.",
    "revision": "2d07ee808dc921f337e3140f275a9f67c0155d0a-dirty",
    "digest": "e300395c57c62e3f60285099dfb3ce6d103a6a4c893ea9e5bb076ae69e87205a",
    "evidence": [
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/roles-GUgP9C",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/qualified-race.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/roles-GUgP9C": "88ac3b23b0997a3f664b3ab7fa24960ed267d41908aa2c8537634ac99794924e",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/qualified-race.log": "500742656e8ca839c8816e491b8f7b1f792506758009b44973592b366a885c32"
    }
  },
  {
    "id": "recovery",
    "attempt": 1,
    "verdict": "pass",
    "observed": "Both engines repaired 2/absent, 3/absent, 2/1, 3/1 and 1/2 without startup. Prepared retry and active refusal passed.",
    "revision": "2d07ee808dc921f337e3140f275a9f67c0155d0a-dirty",
    "digest": "e300395c57c62e3f60285099dfb3ce6d103a6a4c893ea9e5bb076ae69e87205a",
    "evidence": [
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/roles-GUgP9C",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/qualified-packages.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/roles-GUgP9C": "88ac3b23b0997a3f664b3ab7fa24960ed267d41908aa2c8537634ac99794924e",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/qualified-packages.log": "4c31dc30b48b5ea69bbc756493540ea40be6e731b9b3da0595de1e31771f8c8d"
    }
  },
  {
    "id": "draft",
    "attempt": 1,
    "verdict": "pass",
    "observed": "Saved inactive drafts survived reload. The stale tab kept its edit after a 409 and saved after refresh on both viewports.",
    "revision": "2d07ee808dc921f337e3140f275a9f67c0155d0a-dirty",
    "digest": "e300395c57c62e3f60285099dfb3ce6d103a6a4c893ea9e5bb076ae69e87205a",
    "evidence": [
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/qualified-packages.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-YyXzUQ/auth.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-YyXzUQ/mobile-chrome.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/qualified-packages.log": "4c31dc30b48b5ea69bbc756493540ea40be6e731b9b3da0595de1e31771f8c8d",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-YyXzUQ/auth.log": "3bb1a88a59b0e75087a96dcbe94f1ae56943fb1d7944b6da8ceaddfd92f6352d",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-YyXzUQ/mobile-chrome.log": "0440d27dce1f888c8111cf9a6529237dfb8ed8803f21e4010df2feedf5dbf4a8",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-YyXzUQ/auth/auth-team-sso--rollback-pr-9c667-can-save-and-reload-a-draft-auth/desktop-draft.png": "28c1c29946a9bc5b53d8df4c026adc183122b5eaad49d0bf26a7959415f963e6",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-YyXzUQ/mobile-chrome/auth-mobile-team-sso--roll-0aeb8-load-a-draft-in-legacy-mode-mobile-chrome/phone-draft.png": "63b494762d8fe9251bc7753170f8a80b5241a3ffaaf7866cffb4508bfd1db5e7",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-YyXzUQ/auth/auth-team-sso--rollback-pr-9c667-can-save-and-reload-a-draft-auth/desktop-stale.png": "24d2813fb519540e86cf43c1e5ba3b31eae7e1868c6489b4deb4dbd307e7181e",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-YyXzUQ/mobile-chrome/auth-mobile-team-sso--roll-0aeb8-load-a-draft-in-legacy-mode-mobile-chrome/phone-stale.png": "d6ecf6d151c7b053b7c36f2e34c400b7ee5e6a5509464585ae361317653c24cd"
    },
    "review": {
      "desktop/draft": {
        "capture": "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-YyXzUQ/auth/auth-team-sso--rollback-pr-9c667-can-save-and-reload-a-draft-auth/desktop-draft.png",
        "simplicity": "The selected provider shows a disabled draft and its callback after reload.",
        "visual": "Provider tabs, draft status and callback copy control remain distinct. The content is clear of the settings sidebar.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/draft": {
        "capture": "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-YyXzUQ/mobile-chrome/auth-mobile-team-sso--roll-0aeb8-load-a-draft-in-legacy-mode-mobile-chrome/phone-draft.png",
        "simplicity": "The selected provider shows a disabled draft and its callback after reload.",
        "visual": "Provider tabs, draft status and callback copy control remain distinct. The phone layout wraps labels into one column.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/stale": {
        "capture": "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-YyXzUQ/auth/auth-team-sso--rollback-pr-9c667-can-save-and-reload-a-draft-auth/desktop-stale.png",
        "simplicity": "The conflict explains the newer revision and offers keep or discard while preserving the edited domain.",
        "visual": "The outlined conflict panel appears above the retained domain entry with both recovery actions visible. The content is clear of the settings sidebar.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/stale": {
        "capture": "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-YyXzUQ/mobile-chrome/auth-mobile-team-sso--roll-0aeb8-load-a-draft-in-legacy-mode-mobile-chrome/phone-stale.png",
        "simplicity": "The conflict explains the newer revision and offers keep or discard while preserving the edited domain.",
        "visual": "The outlined conflict panel appears above the retained domain entry with both recovery actions visible. The phone layout wraps labels into one column.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "backup",
    "attempt": 1,
    "verdict": "pass",
    "observed": "SQLite snapshot and PostgreSQL custom dump matched their isolated restores. A separate application owner reopened the prepared PostgreSQL target. Changed backups, changed rows and unsafe host state were refused.",
    "revision": "2d07ee808dc921f337e3140f275a9f67c0155d0a-dirty",
    "digest": "e300395c57c62e3f60285099dfb3ce6d103a6a4c893ea9e5bb076ae69e87205a",
    "evidence": [
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/roles-GUgP9C",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/docs.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/roles-GUgP9C": "88ac3b23b0997a3f664b3ab7fa24960ed267d41908aa2c8537634ac99794924e",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/docs.log": "ced9fe1bbd2692ad89ac17af81003d94a645fda32d01040f4e27df119ae9b968"
    }
  },
  {
    "id": "reports",
    "attempt": 1,
    "verdict": "pass",
    "observed": "Verified ten cells for each pinned Order 01–05. Strict comparator and negative report tests passed.",
    "revision": "2d07ee808dc921f337e3140f275a9f67c0155d0a-dirty",
    "digest": "e300395c57c62e3f60285099dfb3ce6d103a6a4c893ea9e5bb076ae69e87205a",
    "evidence": [
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/qualified-packages.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/ordinary-profile.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/strict2.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/matrix01-tfkg_43d/report.json",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/matrix02-444ru3pu/report.json",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/matrix03-52jiwnzq/report.json",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/matrix04-icnpko50/report.json",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/matrix05-91d73nw_/report.json"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/qualified-packages.log": "4c31dc30b48b5ea69bbc756493540ea40be6e731b9b3da0595de1e31771f8c8d",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/ordinary-profile.log": "ed0ba9ed894068371c7095e2c4c85340b5a1f9f77a8873bec6117ca4be4d1abc",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/strict2.log": "669f2a41f398b9803016d770246c16dda804a5bf9acd011678b2e8c0873e7311",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/matrix01-tfkg_43d/report.json": "5840a8b0649204a21cd358f5aa63ea57a07cc307d4c0eeabc5129b1eff94e472",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/matrix02-444ru3pu/report.json": "113fdc596d47cf0f6ade44baeb1bbb09d06f58eb0216ff12bf0aa16e586ac69e",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/matrix03-52jiwnzq/report.json": "ee701b23b802d260fa3f7090deefb0afbb385c669438c3318ade81199ff93b0d",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/matrix04-icnpko50/report.json": "2fb92491ddf3cb6cba799c2b5c7a2c9dff53e2759e1d6d5f9f812a8423c32dbf",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/matrix05-91d73nw_/report.json": "26f171cf9b6329553b0de532acfec660e25ed87bb7772d355fa8fdf8b194967a"
    }
  },
  {
    "id": "atomic",
    "attempt": 2,
    "verdict": "pass",
    "observed": "Both engines rolled back after auth and grant changes, cancellation and process exit. Retry committed once. CLI rejected mismatched confirmation and repeated preparation kept one backup.",
    "revision": "d303b030c8fc44e290f4be01eae84179865a856c-dirty",
    "digest": "b96c4f13d29674f019486ec075d32c1fced9a3279409b02a4400c32f725e1612",
    "evidence": [
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/batch-roles.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/batch-race.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/batch-roles.log": "9868804264cc9acfdfbda24a68df12544d810147e9deac0f5c115d1c1e3a8608",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/batch-race.log": "f8bfa43300766765bf6ee47b4b7abc6a1517b097074a6ff8a5f966197da997bf"
    },
    "resolution": "Rechecked preparation, recovery, file identity, strict upgrade reports and browser behavior after the review fixes."
  },
  {
    "id": "recovery",
    "attempt": 2,
    "verdict": "pass",
    "observed": "Both engines repaired 2/absent, 3/absent, 2/1, 3/1 and 1/2 without startup. Prepared retry and active refusal passed.",
    "revision": "d303b030c8fc44e290f4be01eae84179865a856c-dirty",
    "digest": "b96c4f13d29674f019486ec075d32c1fced9a3279409b02a4400c32f725e1612",
    "evidence": [
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/batch-roles.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/batch-packages.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/batch-roles.log": "9868804264cc9acfdfbda24a68df12544d810147e9deac0f5c115d1c1e3a8608",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/batch-packages.log": "ea14e9bf51d8487a9aa48b594c6db348fb2e10a16ed595258f36b522d2a7a3a0"
    },
    "resolution": "Rechecked preparation, recovery, file identity, strict upgrade reports and browser behavior after the review fixes."
  },
  {
    "id": "draft",
    "attempt": 2,
    "verdict": "pass",
    "observed": "Saved inactive drafts survived reload. The stale tab kept its edit after a 409 and saved after refresh on both viewports.",
    "revision": "d303b030c8fc44e290f4be01eae84179865a856c-dirty",
    "digest": "b96c4f13d29674f019486ec075d32c1fced9a3279409b02a4400c32f725e1612",
    "evidence": [
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/batch-packages.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-repair-jbvBm4/auth.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-repair-jbvBm4/mobile-chrome.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/batch-packages.log": "ea14e9bf51d8487a9aa48b594c6db348fb2e10a16ed595258f36b522d2a7a3a0",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-repair-jbvBm4/auth.log": "ef21a006a86ae51f3925b2a461650dcd54b1b39a5aae4fd62cca4ed7dc3c5295",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-repair-jbvBm4/mobile-chrome.log": "2e54c1949b3ec0bddadd548ca3efdbfcc15fb1c4e64f32881eddfc69d1a2ef3c",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-repair-jbvBm4/auth/auth-team-sso--rollback-pr-9c667-can-save-and-reload-a-draft-auth/desktop-draft.png": "f2a7aa6bf648df4ce7eee632c1f0f2b8550cde86e5eaf69792d68311530ed5cf",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-repair-jbvBm4/mobile-chrome/auth-mobile-team-sso--roll-0aeb8-load-a-draft-in-legacy-mode-mobile-chrome/phone-draft.png": "cd80e528ec36d4e5e2fd7b62cedc232184a7a406ac5aa4c32b3ec9eea0caf3b9",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-repair-jbvBm4/auth/auth-team-sso--rollback-pr-9c667-can-save-and-reload-a-draft-auth/desktop-stale.png": "4d2169aef7f1a6c831ab3aec717d5739676dcdeaf2bc73916a0cedbb6bcb9a51",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-repair-jbvBm4/mobile-chrome/auth-mobile-team-sso--roll-0aeb8-load-a-draft-in-legacy-mode-mobile-chrome/phone-stale.png": "1777907d73b6a751efe6ebd7001b76feff9e1d933b6550131df1e87c3cf540cd"
    },
    "review": {
      "desktop/draft": {
        "capture": "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-repair-jbvBm4/auth/auth-team-sso--rollback-pr-9c667-can-save-and-reload-a-draft-auth/desktop-draft.png",
        "simplicity": "The selected provider shows a disabled draft and its callback after reload.",
        "visual": "Provider tabs, draft status and callback copy control remain distinct. The content is clear of the settings sidebar.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/draft": {
        "capture": "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-repair-jbvBm4/mobile-chrome/auth-mobile-team-sso--roll-0aeb8-load-a-draft-in-legacy-mode-mobile-chrome/phone-draft.png",
        "simplicity": "The selected provider shows a disabled draft and its callback after reload.",
        "visual": "Provider tabs, draft status and callback copy control remain distinct. The phone layout wraps labels into one column.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/stale": {
        "capture": "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-repair-jbvBm4/auth/auth-team-sso--rollback-pr-9c667-can-save-and-reload-a-draft-auth/desktop-stale.png",
        "simplicity": "The conflict explains the newer revision and offers keep or discard while preserving the edited domain.",
        "visual": "The outlined conflict panel appears above the retained domain entry with both recovery actions visible. The content is clear of the settings sidebar.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/stale": {
        "capture": "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-repair-jbvBm4/mobile-chrome/auth-mobile-team-sso--roll-0aeb8-load-a-draft-in-legacy-mode-mobile-chrome/phone-stale.png",
        "simplicity": "The conflict explains the newer revision and offers keep or discard while preserving the edited domain.",
        "visual": "The outlined conflict panel appears above the retained domain entry with both recovery actions visible. The phone layout wraps labels into one column.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    },
    "resolution": "Rechecked preparation, recovery, file identity, strict upgrade reports and browser behavior after the review fixes."
  },
  {
    "id": "backup",
    "attempt": 2,
    "verdict": "pass",
    "observed": "SQLite snapshot and PostgreSQL custom dump matched their isolated restores. A separate application owner reopened the prepared PostgreSQL target. Changed backups, changed rows and unsafe host state were refused. File replacement was detected on Linux. Windows amd64 identity tests cross-compiled only.",
    "revision": "d303b030c8fc44e290f4be01eae84179865a856c-dirty",
    "digest": "b96c4f13d29674f019486ec075d32c1fced9a3279409b02a4400c32f725e1612",
    "evidence": [
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/batch-roles.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/batch-windows.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/docs.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/batch-roles.log": "9868804264cc9acfdfbda24a68df12544d810147e9deac0f5c115d1c1e3a8608",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/batch-windows.log": "5fcced063b3b51e13203457a8a6fb7333dc1083af648ac64721e5fd52ffcf92e",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/docs.log": "ced9fe1bbd2692ad89ac17af81003d94a645fda32d01040f4e27df119ae9b968"
    },
    "resolution": "Rechecked preparation, recovery, file identity, strict upgrade reports and browser behavior after the review fixes."
  },
  {
    "id": "reports",
    "attempt": 2,
    "verdict": "pass",
    "observed": "Verified ten cells for each pinned Order 01–05. Strict comparator and negative report tests passed.",
    "revision": "d303b030c8fc44e290f4be01eae84179865a856c-dirty",
    "digest": "b96c4f13d29674f019486ec075d32c1fced9a3279409b02a4400c32f725e1612",
    "evidence": [
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/batch-packages.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/strict-batch.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/review-matrix01-jlx2cq7j/report.json",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/review-matrix02-hj_rlmcg/report.json",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/review-matrix03-ncvtzit_/report.json",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/review-matrix04-z_aqbarq/report.json",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/review-matrix05-t_sbod9n/report.json"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/batch-packages.log": "ea14e9bf51d8487a9aa48b594c6db348fb2e10a16ed595258f36b522d2a7a3a0",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/strict-batch.log": "a62cba3e79e1872004e3e07f4102856d9b120ed92b16c3bd14e46398f1c6e550",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/review-matrix01-jlx2cq7j/report.json": "8de55546ff029c5b5e4ab099eaf03b68ca3c13a5dd46fa9dc151aebc0073e4db",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/review-matrix02-hj_rlmcg/report.json": "5e59333114b9e8b149782a99f8719e74e6a441c9d5801dd95b764ff996fed197",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/review-matrix03-ncvtzit_/report.json": "2f44e2234e68eef7e9bd064fa5fb9fc48dc43e23b5e94acaa6fe5a9acbd07fe8",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/review-matrix04-z_aqbarq/report.json": "d7837834bc37484fa5f83c1c99b1c82d398dbb5ab4c8bd1af5f41e0f2ebbdaa6",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/review-matrix05-t_sbod9n/report.json": "ef8168e24520e0c779f9ba3526f4cf9f24864a7529924cebb4edfb62c1f69248"
    },
    "resolution": "Rechecked preparation, recovery, file identity, strict upgrade reports and browser behavior after the review fixes."
  },
  {
    "id": "atomic",
    "attempt": 3,
    "verdict": "pass",
    "observed": "Both engines rolled back after auth and grant changes, cancellation and process exit. Retry committed once. CLI rejected mismatched confirmation and repeated preparation kept one backup.",
    "revision": "34d8424ca1c9d68acb26d07c5c265d3a8dad3062-dirty",
    "digest": "8f86833e7cf79be51568174a5dc4dfea36cfcf0ed058a4d4b415e562f2abdbd5",
    "evidence": [
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-roles.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-race.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-roles.log": "6f5c8d802860b326b79a351d3a4825db3dfa0f49c1bb7fb040213d1bb11e0d97",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-race.log": "1d19b89c619b1e53de8c52eb4941d90cddcf57c24f2997c559efd41dd20d07f3"
    },
    "resolution": "Rechecked recovery durability, TLS configuration, keyword PostgreSQL connections, unit predicates and persistence after stale-draft recovery. Reverified all five historical upgrade reports."
  },
  {
    "id": "recovery",
    "attempt": 3,
    "verdict": "pass",
    "observed": "Uppercase root predicates failed without schema or row drift on both engines. Both engines repaired 2/absent, 3/absent, 2/1, 3/1 and 1/2 without startup. Prepared retry and active refusal passed.",
    "revision": "34d8424ca1c9d68acb26d07c5c265d3a8dad3062-dirty",
    "digest": "8f86833e7cf79be51568174a5dc4dfea36cfcf0ed058a4d4b415e562f2abdbd5",
    "evidence": [
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-roles.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-packages.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-roles.log": "6f5c8d802860b326b79a351d3a4825db3dfa0f49c1bb7fb040213d1bb11e0d97",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-packages.log": "445bd8179c605cca17cf321927ca4b40bf2abb412818858f6b6532142245cd5b"
    },
    "resolution": "Rechecked recovery durability, TLS configuration, keyword PostgreSQL connections, unit predicates and persistence after stale-draft recovery. Reverified all five historical upgrade reports."
  },
  {
    "id": "draft",
    "attempt": 3,
    "verdict": "pass",
    "observed": "Saved inactive drafts survived reload. The stale tab kept its edit after a 409 and saved after refresh. A second reload showed the edited domains and disabled policy on both viewports.",
    "revision": "34d8424ca1c9d68acb26d07c5c265d3a8dad3062-dirty",
    "digest": "8f86833e7cf79be51568174a5dc4dfea36cfcf0ed058a4d4b415e562f2abdbd5",
    "evidence": [
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-packages.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-rabbit-cDgL2e/auth.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-rabbit-cDgL2e/mobile-chrome.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-packages.log": "445bd8179c605cca17cf321927ca4b40bf2abb412818858f6b6532142245cd5b",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-rabbit-cDgL2e/auth.log": "f6e7605b03d241d36b587b881a6535626199b2210683f736737235a986d4a44d",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-rabbit-cDgL2e/mobile-chrome.log": "48d8636ee908c7ef98d00399a78795e1426d0d78ceda04dcb07ab1cda1c702a0",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-rabbit-cDgL2e/auth/auth-team-sso--rollback-pr-9c667-can-save-and-reload-a-draft-auth/desktop-draft.png": "3f839779a7b3ec0d9a08c30560aea4d8f666eaa305041143b91fa7762fad8126",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-rabbit-cDgL2e/mobile-chrome/auth-mobile-team-sso--roll-0aeb8-load-a-draft-in-legacy-mode-mobile-chrome/phone-draft.png": "7b69db431d1a0292021019709869aea73c9e328a6ead2fd49a1915763dbe4673",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-rabbit-cDgL2e/auth/auth-team-sso--rollback-pr-9c667-can-save-and-reload-a-draft-auth/desktop-stale.png": "21d4779197f543481913e21d98a9854d195be9ce101cac6462f9f112018a58ea",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-rabbit-cDgL2e/mobile-chrome/auth-mobile-team-sso--roll-0aeb8-load-a-draft-in-legacy-mode-mobile-chrome/phone-stale.png": "f6eb7764524dbf7d08083635c89d3dc5c82c3830effc6342df8d7ffc97b46dea"
    },
    "review": {
      "desktop/draft": {
        "capture": "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-rabbit-cDgL2e/auth/auth-team-sso--rollback-pr-9c667-can-save-and-reload-a-draft-auth/desktop-draft.png",
        "simplicity": "The selected provider shows a disabled draft and its callback after reload.",
        "visual": "Provider tabs, draft status and callback copy control remain distinct. The content is clear of the settings sidebar.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/draft": {
        "capture": "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-rabbit-cDgL2e/mobile-chrome/auth-mobile-team-sso--roll-0aeb8-load-a-draft-in-legacy-mode-mobile-chrome/phone-draft.png",
        "simplicity": "The selected provider shows a disabled draft and its callback after reload.",
        "visual": "Provider tabs, draft status and callback copy control remain distinct. The phone layout wraps labels into one column.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/stale": {
        "capture": "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-rabbit-cDgL2e/auth/auth-team-sso--rollback-pr-9c667-can-save-and-reload-a-draft-auth/desktop-stale.png",
        "simplicity": "The conflict explains the newer revision and offers keep or discard while preserving the edited domain.",
        "visual": "The outlined conflict panel appears above the retained domain entry with both recovery actions visible. The content is clear of the settings sidebar.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/stale": {
        "capture": "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-rabbit-cDgL2e/mobile-chrome/auth-mobile-team-sso--roll-0aeb8-load-a-draft-in-legacy-mode-mobile-chrome/phone-stale.png",
        "simplicity": "The conflict explains the newer revision and offers keep or discard while preserving the edited domain.",
        "visual": "The outlined conflict panel appears above the retained domain entry with both recovery actions visible. The phone layout wraps labels into one column.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    },
    "resolution": "Rechecked recovery durability, TLS configuration, keyword PostgreSQL connections, unit predicates and persistence after stale-draft recovery. Reverified all five historical upgrade reports."
  },
  {
    "id": "backup",
    "attempt": 3,
    "verdict": "pass",
    "observed": "SQLite snapshot and PostgreSQL custom dump matched their isolated restores. A separate application owner reopened the prepared PostgreSQL target. Changed backups, changed rows and unsafe host state were refused. File replacement was detected on Linux. Nested backup directories and all parents through home synced before DDL. Each injected directory error propagated. Client certificate settings survived environment filtering. URI and keyword DSNs passed. Windows amd64 file operations cross-compiled only.",
    "revision": "34d8424ca1c9d68acb26d07c5c265d3a8dad3062-dirty",
    "digest": "8f86833e7cf79be51568174a5dc4dfea36cfcf0ed058a4d4b415e562f2abdbd5",
    "evidence": [
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-roles.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/green-keyword.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/green-link.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-windows.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/docs.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-roles.log": "6f5c8d802860b326b79a351d3a4825db3dfa0f49c1bb7fb040213d1bb11e0d97",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/green-keyword.log": "48f9385f9b855ad0478f094fd1e42db7c125ad45274dee5951f7fa9dd0879786",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/green-link.log": "0a8eae31ca87e181743f262e9f7b8c973b4f99ea04773e7277686fa0be943b08",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-windows.log": "a07e0c3d3a6b9bb562bbe49e164ea82e2b486e8951a02e351308ae6daed5d436",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/docs.log": "ced9fe1bbd2692ad89ac17af81003d94a645fda32d01040f4e27df119ae9b968"
    },
    "resolution": "Rechecked recovery durability, TLS configuration, keyword PostgreSQL connections, unit predicates and persistence after stale-draft recovery. Reverified all five historical upgrade reports."
  },
  {
    "id": "reports",
    "attempt": 3,
    "verdict": "pass",
    "observed": "Verified ten cells for each pinned Order 01–05. Strict comparator and negative report tests passed.",
    "revision": "34d8424ca1c9d68acb26d07c5c265d3a8dad3062-dirty",
    "digest": "8f86833e7cf79be51568174a5dc4dfea36cfcf0ed058a4d4b415e562f2abdbd5",
    "evidence": [
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-packages.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/strict-rabbit.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-matrix01-chk5_pn4/report.json",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-matrix02-rp1iovwu/report.json",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-matrix03-gfkvpe6y/report.json",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-matrix04-64_ggnd8/report.json",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-matrix05-9mfiy9lo/report.json"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-packages.log": "445bd8179c605cca17cf321927ca4b40bf2abb412818858f6b6532142245cd5b",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/strict-rabbit.log": "c5337fbb4ddf2f66c6214d07540a31fa0b290799dee485cb51d16c724853843d",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-matrix01-chk5_pn4/report.json": "8b2958f87b42cf2cde3c9aa19283d8e7bab8d0e2f406b8035ebea3c7302eadcf",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-matrix02-rp1iovwu/report.json": "40d4f02e7267e43b2b2861f98f0591c0f30c6cfc13ac8e9f3d7a097f62f28e2a",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-matrix03-gfkvpe6y/report.json": "d2da8085b5b4759f1f723e1206effe97a296c337927a6cfa3876721340aa4846",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-matrix04-64_ggnd8/report.json": "6312b21fa1b506bfc26972a9e7184d43ef2f4a026d3cd49ffa73be7c2791532e",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-matrix05-9mfiy9lo/report.json": "d0a3e81c3e2b6fc70efc1384aba4eb06aaf9f6f44a9976e17b9d238f9536448c"
    },
    "resolution": "Rechecked recovery durability, TLS configuration, keyword PostgreSQL connections, unit predicates and persistence after stale-draft recovery. Reverified all five historical upgrade reports."
  },
  {
    "id": "atomic",
    "attempt": 4,
    "verdict": "pass",
    "observed": "Both engines rolled back after auth and grant changes, cancellation and process exit. Retry committed once. CLI rejected mismatched confirmation and repeated preparation kept one backup.",
    "revision": "34d8424ca1c9d68acb26d07c5c265d3a8dad3062-dirty",
    "digest": "e6ce5b7fc7eb855a5a088ba398f6911850d3c0287fd921b8f2079f05fa2f3f7e",
    "evidence": [
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-roles.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-race.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-roles.log": "6f5c8d802860b326b79a351d3a4825db3dfa0f49c1bb7fb040213d1bb11e0d97",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-race.log": "1d19b89c619b1e53de8c52eb4941d90cddcf57c24f2997c559efd41dd20d07f3"
    },
    "resolution": "Retained the previous product evidence. This batch changes CI configuration and the prerequisite selector checker only."
  },
  {
    "id": "recovery",
    "attempt": 4,
    "verdict": "pass",
    "observed": "Uppercase root predicates failed without schema or row drift on both engines. Both engines repaired 2/absent, 3/absent, 2/1, 3/1 and 1/2 without startup. Prepared retry and active refusal passed.",
    "revision": "34d8424ca1c9d68acb26d07c5c265d3a8dad3062-dirty",
    "digest": "e6ce5b7fc7eb855a5a088ba398f6911850d3c0287fd921b8f2079f05fa2f3f7e",
    "evidence": [
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-roles.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-packages.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-roles.log": "6f5c8d802860b326b79a351d3a4825db3dfa0f49c1bb7fb040213d1bb11e0d97",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-packages.log": "445bd8179c605cca17cf321927ca4b40bf2abb412818858f6b6532142245cd5b"
    },
    "resolution": "Retained the previous product evidence. This batch changes CI configuration and the prerequisite selector checker only."
  },
  {
    "id": "draft",
    "attempt": 4,
    "verdict": "pass",
    "observed": "Saved inactive drafts survived reload. The stale tab kept its edit after a 409 and saved after refresh. A second reload showed the edited domains and disabled policy on both viewports.",
    "revision": "34d8424ca1c9d68acb26d07c5c265d3a8dad3062-dirty",
    "digest": "e6ce5b7fc7eb855a5a088ba398f6911850d3c0287fd921b8f2079f05fa2f3f7e",
    "evidence": [
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-packages.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-rabbit-cDgL2e/auth.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-rabbit-cDgL2e/mobile-chrome.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-packages.log": "445bd8179c605cca17cf321927ca4b40bf2abb412818858f6b6532142245cd5b",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-rabbit-cDgL2e/auth.log": "f6e7605b03d241d36b587b881a6535626199b2210683f736737235a986d4a44d",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-rabbit-cDgL2e/mobile-chrome.log": "48d8636ee908c7ef98d00399a78795e1426d0d78ceda04dcb07ab1cda1c702a0",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-rabbit-cDgL2e/auth/auth-team-sso--rollback-pr-9c667-can-save-and-reload-a-draft-auth/desktop-draft.png": "3f839779a7b3ec0d9a08c30560aea4d8f666eaa305041143b91fa7762fad8126",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-rabbit-cDgL2e/mobile-chrome/auth-mobile-team-sso--roll-0aeb8-load-a-draft-in-legacy-mode-mobile-chrome/phone-draft.png": "7b69db431d1a0292021019709869aea73c9e328a6ead2fd49a1915763dbe4673",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-rabbit-cDgL2e/auth/auth-team-sso--rollback-pr-9c667-can-save-and-reload-a-draft-auth/desktop-stale.png": "21d4779197f543481913e21d98a9854d195be9ce101cac6462f9f112018a58ea",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-rabbit-cDgL2e/mobile-chrome/auth-mobile-team-sso--roll-0aeb8-load-a-draft-in-legacy-mode-mobile-chrome/phone-stale.png": "f6eb7764524dbf7d08083635c89d3dc5c82c3830effc6342df8d7ffc97b46dea"
    },
    "review": {
      "desktop/draft": {
        "capture": "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-rabbit-cDgL2e/auth/auth-team-sso--rollback-pr-9c667-can-save-and-reload-a-draft-auth/desktop-draft.png",
        "simplicity": "The selected provider shows a disabled draft and its callback after reload.",
        "visual": "Provider tabs, draft status and callback copy control remain distinct. The content is clear of the settings sidebar.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/draft": {
        "capture": "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-rabbit-cDgL2e/mobile-chrome/auth-mobile-team-sso--roll-0aeb8-load-a-draft-in-legacy-mode-mobile-chrome/phone-draft.png",
        "simplicity": "The selected provider shows a disabled draft and its callback after reload.",
        "visual": "Provider tabs, draft status and callback copy control remain distinct. The phone layout wraps labels into one column.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/stale": {
        "capture": "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-rabbit-cDgL2e/auth/auth-team-sso--rollback-pr-9c667-can-save-and-reload-a-draft-auth/desktop-stale.png",
        "simplicity": "The conflict explains the newer revision and offers keep or discard while preserving the edited domain.",
        "visual": "The outlined conflict panel appears above the retained domain entry with both recovery actions visible. The content is clear of the settings sidebar.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/stale": {
        "capture": "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/visual-rabbit-cDgL2e/mobile-chrome/auth-mobile-team-sso--roll-0aeb8-load-a-draft-in-legacy-mode-mobile-chrome/phone-stale.png",
        "simplicity": "The conflict explains the newer revision and offers keep or discard while preserving the edited domain.",
        "visual": "The outlined conflict panel appears above the retained domain entry with both recovery actions visible. The phone layout wraps labels into one column.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    },
    "resolution": "Retained the previous product evidence. This batch changes CI configuration and the prerequisite selector checker only."
  },
  {
    "id": "backup",
    "attempt": 4,
    "verdict": "pass",
    "observed": "SQLite snapshot and PostgreSQL custom dump matched their isolated restores. A separate application owner reopened the prepared PostgreSQL target. Changed backups, changed rows and unsafe host state were refused. File replacement was detected on Linux. Nested backup directories and all parents through home synced before DDL. Each injected directory error propagated. Client certificate settings survived environment filtering. URI and keyword DSNs passed. Windows amd64 file operations cross-compiled only.",
    "revision": "34d8424ca1c9d68acb26d07c5c265d3a8dad3062-dirty",
    "digest": "e6ce5b7fc7eb855a5a088ba398f6911850d3c0287fd921b8f2079f05fa2f3f7e",
    "evidence": [
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-roles.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/green-keyword.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/green-link.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-windows.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/docs.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-roles.log": "6f5c8d802860b326b79a351d3a4825db3dfa0f49c1bb7fb040213d1bb11e0d97",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/green-keyword.log": "48f9385f9b855ad0478f094fd1e42db7c125ad45274dee5951f7fa9dd0879786",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/green-link.log": "0a8eae31ca87e181743f262e9f7b8c973b4f99ea04773e7277686fa0be943b08",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-windows.log": "a07e0c3d3a6b9bb562bbe49e164ea82e2b486e8951a02e351308ae6daed5d436",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/docs.log": "ced9fe1bbd2692ad89ac17af81003d94a645fda32d01040f4e27df119ae9b968"
    },
    "resolution": "Retained the previous product evidence. This batch changes CI configuration and the prerequisite selector checker only."
  },
  {
    "id": "reports",
    "attempt": 4,
    "verdict": "pass",
    "observed": "Verified ten cells for each pinned Order 01–05. Strict comparator and negative report tests passed.",
    "revision": "169a200fdb941e28c63cf714dbd69629ba4acc44-dirty",
    "digest": "e6ce5b7fc7eb855a5a088ba398f6911850d3c0287fd921b8f2079f05fa2f3f7e",
    "evidence": [
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-packages.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/strict-rabbit.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-matrix01-chk5_pn4/report.json",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-matrix02-rp1iovwu/report.json",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-matrix03-gfkvpe6y/report.json",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-matrix04-64_ggnd8/report.json",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-matrix05-9mfiy9lo/report.json",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/focused-final-FFDvAn/prerequisite-focused.jsonl",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/focused-final-FFDvAn/checker.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/focused-final-FFDvAn/checker-negative.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/focused-final-FFDvAn/outcomes.txt",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/focused-final-FFDvAn/upgrade-recheck.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-packages.log": "445bd8179c605cca17cf321927ca4b40bf2abb412818858f6b6532142245cd5b",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/strict-rabbit.log": "c5337fbb4ddf2f66c6214d07540a31fa0b290799dee485cb51d16c724853843d",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-matrix01-chk5_pn4/report.json": "8b2958f87b42cf2cde3c9aa19283d8e7bab8d0e2f406b8035ebea3c7302eadcf",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-matrix02-rp1iovwu/report.json": "40d4f02e7267e43b2b2861f98f0591c0f30c6cfc13ac8e9f3d7a097f62f28e2a",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-matrix03-gfkvpe6y/report.json": "d2da8085b5b4759f1f723e1206effe97a296c337927a6cfa3876721340aa4846",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-matrix04-64_ggnd8/report.json": "6312b21fa1b506bfc26972a9e7184d43ef2f4a026d3cd49ffa73be7c2791532e",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/rabbit-matrix05-9mfiy9lo/report.json": "d0a3e81c3e2b6fc70efc1384aba4eb06aaf9f6f44a9976e17b9d238f9536448c",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/focused-final-FFDvAn/prerequisite-focused.jsonl": "5a68e40169475344e53487cec78f6f48b295cec6c1a17b74bf4c7f4d9eca6f2f",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/focused-final-FFDvAn/checker.log": "2bea4afd600399dba713ce14bbf50d5baee10c725f01374a432d3be9fdd19696",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/focused-final-FFDvAn/checker-negative.log": "bf4d8316e86a406b54224736445e244515296177032d0ad85852d4121d26eaaa",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/focused-final-FFDvAn/outcomes.txt": "088774bda270656d25c35fb1a24222252a069db70daa4e669924b68534587204",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/focused-final-FFDvAn/upgrade-recheck.log": "93f4428b4a17c2dd5228c50c53e6952c41b7148fda8574613f0b4f59036ecd97"
    },
    "resolution": "Retained the previous product evidence. This batch changes CI configuration and the prerequisite selector checker only. The focused workflow passed with all SQLite and PostgreSQL cases. The updated checker also accepted the five retained historical upgrade reports."
  }
]
```
