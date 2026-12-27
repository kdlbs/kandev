---
id: "04-comparison"
specification_version: 1
title: "Compare matched runs and verify the integrated verdict"
status: pending
wave: 4
depends_on: ["01-baseline", "02-build-reuse", "03-suite-layout"]
finishes_after: []
plan: plan.md
requirements:
  - REQ-CI-SSO-001
  - REQ-CI-SSO-002
acceptance_criteria:
  - AC-CI-SSO-001.1
  - AC-CI-SSO-001.2
  - AC-CI-SSO-002.1
  - AC-CI-SSO-002.2
system_design:
  - ../../specs/ci/system-design/sso-integration-verification.md
---

# Task 04 – Compare matched runs and verify the integrated verdict

## Summary

Prove the integrated job graph, coverage and performance against a matched control. Compare actual queue and runner use and record any unmet goals before recommending adoption.

## In scope

Reconcile evidence receipts and successful hosted verdict at the exact tested head, reproduce the six review-first checks clock, and preserve the distribution rollback verification boundary.

## Out of scope

Synthetic production failures, merge protection edits, repeated full dispatch for unexplained failures, and release or publication.

## Acceptance

- Reconcile matched runs, artifact identities, job/step/count reports and exact SSO gate outcome. Report wall time, summed runner-minutes, peak jobs, scheduler and observed runner waits, with targets and limitations visible.
- Retain the post-#6270 rollback proof on applicable changed inputs. Retain PNG browser captures already required by the hosted checker as private evidence for both layouts.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".github/scripts/ci-gates_test.py",
    ".github/scripts/full-ci-admission.cjs",
    ".github/scripts/full-ci-admission.test.cjs",
    ".github/scripts/full-ci-gate.py",
    ".github/scripts/full-ci-gate_test.py",
    "apps/backend/internal/launcher/maintenance_auth_recovery_run.go",
    "apps/backend/internal/launcher/maintenance_sso_postgres.go",
    ".github/scripts/sso-test-results.py",
    ".github/scripts/sso_editor_clock_overlay.py",
    ".github/scripts/sso_editor_clock_overlay_test.py",
    ".github/scripts/sso_test_results_test.py",
    ".github/workflows/full-ci.yml",
    ".github/workflows/sso-account-lifecycle-validation.yml",
    "apps/backend/go.mod",
    "apps/backend/go.sum",
    "apps/backend/internal/backendapp/auth_plugin_bridge_test.go",
    "apps/backend/internal/backendapp/sso_binary_rollback_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_cells_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_comparison_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_control_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_harness_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_ordinary_profiles_test.go",
    "apps/backend/internal/launcher/maintenance_auth_recovery_postgres_test.go",
    "apps/web/e2e/tests/auth/mobile-team-sso.spec.ts",
    "apps/web/e2e/tests/auth/team-sso.spec.ts",
    "pluginsdk/go.mod"
  ],
  "scenarios": [
    {
      "id": "hosted-equivalent-suite-and-timing",
      "ac": [
        "AC-CI-SSO-001.1",
        "AC-CI-SSO-001.2",
        "AC-CI-SSO-002.1",
        "AC-CI-SSO-002.2"
      ],
      "owner": "04-comparison",
      "setup": "Authorized exact control/candidate hosted runs, same job scope and runner class, current control and candidate checkouts, pinned reports, and observed routine sample.",
      "action": "Compare admitted Full CI attempts and read back exact SSO output and runner evidence; check a real routine no-heavy run and account for scheduling/resource impact.",
      "expected": "Exact matrix, browsers, checks, controls and applicable verdict pass. Matched elapsed and runner minutes improve. Report queue and target gaps separately.",
      "check": "Use plan.md capture procedure and workflow job/attempt, hashed artifact and full gate readback.",
      "surfaces": [],
      "verification_kind": "hosted",
      "cadence": "integrated",
      "prerequisites": [
        "Explicit authorization and hosted access for matched runs",
        "Completed local A/B/C report and user approval of the proposed hosted runner budget",
        "Approved Order 06 composition for shared executable inputs"
      ]
    },
    {
      "id": "distribution-rollback-continuity",
      "ac": [
        "AC-CI-SSO-002.1"
      ],
      "owner": "04-comparison",
      "setup": "Pinned v0.110.0 release digest, real candidate distribution and disposable PostgreSQL plus isolated SQLite.",
      "action": "Run real release-to-candidate-to-release using the same populated database in both modes and verify exact terminal JSONL and identity evidence.",
      "expected": "Both engines and root pass once, with preserved auth probes and rollback markers. Provenance identifies the correct distribution bytes.",
      "check": "Run the binary roundtrip from the Auth work order when candidate or shared evidence inputs invalidate prior proof; otherwise record exact unaffected proof and its inputs.",
      "surfaces": [],
      "cadence": "integrated"
    }
  ]
}
```

## Verification

Run the manifest's [read-only capture commands](plan.md#reproducible-comparison) for the authorized runs and require an admitted SSO verdict and `Run Backend Tests` wrapper from the same tested merge candidate. Independently validate the desktop `auth` and phone `mobile-chrome` artifact reports by setting `SSO_BROWSER_DIR` to the verified extracted evidence root.

```bash
python3 .github/scripts/sso-test-results.py verify access-ui-browser \
  --desktop "$SSO_BROWSER_DIR/browser-desktop.json" \
  --phone "$SSO_BROWSER_DIR/browser-phone.json"
```
Run the [binary rollback work order](../sso-binary-rollback/task-03-binaries.md) when its inputs change. The following focused readback assumes its verified release and candidate distribution paths, digest, isolated DSN, and private evidence directory are set.

```bash
set -euo pipefail
: "${KANDEV_RELEASE_BIN:?}" "${KANDEV_RELEASE_SHA256:?}" "${KANDEV_CANDIDATE_BIN:?}"
: "${KANDEV_TEST_POSTGRES_DSN:?}" "${KANDEV_SSO_ROLLBACK_EVIDENCE_DIR:?}"
printf '%s  %s\n' "$KANDEV_RELEASE_SHA256" "$KANDEV_RELEASE_BIN" | sha256sum -c -
SSO_ROLLBACK_JSONL="$KANDEV_SSO_ROLLBACK_EVIDENCE_DIR/roundtrip.jsonl"
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -timeout 30m -json \
  -run '^TestSSOBinaryRollback$' ./internal/backendapp) > "$SSO_ROLLBACK_JSONL"
jq -se '[.[] | select((.Action == "pass" or .Action == "skip" or .Action == "fail") and (.Test // "" | startswith("TestSSOBinaryRollback"))) | [.Test, .Action]] | sort == [["TestSSOBinaryRollback","pass"],["TestSSOBinaryRollback/postgres","pass"],["TestSSOBinaryRollback/sqlite","pass"]]' "$SSO_ROLLBACK_JSONL"
```

Run `python3 scripts/plan.py handoff docs/plans/sso-integration-ci --phase implement --base origin/main --summary` after recording proof. Keep hosted proof at its default Implement gate until the parent explicitly authorizes a later gate or a matched hosted validation route. Report any unmet performance goals, any added peak demand, cache instability and unfinished prerequisites, with paired measurements and sample size.

## Files likely touched

- `.github/workflows/sso-account-lifecycle-validation.yml`
- `.github/workflows/full-ci.yml`
- `.github/scripts/full-ci-admission.cjs`
- `.github/scripts/sso-test-results.py`
- `.github/scripts/sso_test_results_test.py`
- `apps/backend/internal/backendapp/sso_upgrade_cells_test.go`
- `apps/backend/internal/backendapp/sso_upgrade_control_test.go`
- `apps/backend/internal/backendapp/sso_upgrade_harness_test.go`
- `apps/backend/internal/backendapp/sso_binary_rollback_test.go`
- `apps/backend/internal/launcher/maintenance_auth_recovery_postgres_test.go`
- `apps/web/e2e/tests/auth/team-sso.spec.ts`
- `apps/web/e2e/tests/auth/mobile-team-sso.spec.ts`

## Dependencies

`01-baseline`, `02-build-reuse`, `03-suite-layout`

## Risks

Overlap or runner image drift can make a faster candidate appear slower. A passing historical dispatch or quick verdict cannot substitute for matching candidate Full CI evidence.

## Parallelism

`sequential`

## Inputs

- Paired CI requirements and design, baseline and comparison procedure in the manifest, and implementation files above.

## Results

Pending.
