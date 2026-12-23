---
id: "02-review-improvements"
specification_version: 1
title: "Apply one consolidated AI-review improvement pass"
status: done
wave: 2
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-GITHUB-AUTHENTICATION-003
acceptance_criteria:
  - AC-INTEGRATIONS-GITHUB-AUTHENTICATION-003.3
  - AC-INTEGRATIONS-GITHUB-AUTHENTICATION-003.4
  - AC-INTEGRATIONS-GITHUB-AUTHENTICATION-003.6
  - AC-INTEGRATIONS-GITHUB-AUTHENTICATION-003.7
system_design:
  - ../../specs/integrations/system-design/github-existing-installation.md
---

# Task 02: AI-review improvements

## Summary

Apply the valid findings from CodeRabbit and Greptile on ready PR #6092 in one additive batch. Historical task 01 receipts remain intact; this work order owns correction evidence.

## In scope

Serialize targeted start with native disconnect, wire the mock registration client ID, document retained-database rollback draining, and make the PostgreSQL verification prerequisite fail fast and export its value.

## Out of scope

New schemas, cross-instance guarantees, workflow approval, deployment, and another improvement round.

## Acceptance

- Targeted start holds the existing mutation gate across snapshot and persistence; mock code/state-only completion works with the stored client ID. Legacy controls remain passing.
- Recovery instructions cover the older-binary cancellation gap; missing DSN stops the persistence block and present DSN is exported.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/github/service_app_auth.go",
    "apps/backend/internal/github/mock_app_runtime.go",
    "apps/backend/internal/github/existing_installation_start_test.go",
    "apps/backend/internal/github/existing_installation_http_test.go",
    "apps/backend/internal/github/existing_installation_test.go",
    "apps/backend/internal/github/service_app_auth_connection_store.go",
    "apps/backend/internal/github/service_connections.go",
    "apps/backend/internal/github/oauth_flow.go",
    "apps/backend/internal/github/mock_controller.go",
    "docs/public/integrations.md",
    "docs/specs/integrations/system-design/github-existing-installation.md",
    "docs/plans/github-existing-installation/task-01-existing-installation.md",
    ".changelog/pr-6092.json"
  ],
  "scenarios": [
    {
      "id": "review-start-lifetime",
      "ac": [
        "AC-INTEGRATIONS-GITHUB-AUTHENTICATION-003.3",
        "AC-INTEGRATIONS-GITHUB-AUTHENTICATION-003.6"
      ],
      "owner": "02-review-improvements",
      "setup": "Registered native HTTP fixture with the real store; observe exclusion at snapshot and flow insertion. Mock registration created through its native mock endpoint.",
      "action": "Start targeted authorization, disconnect, complete stale callback; start/complete mock targeted OAuth with code/state and inspect connection. Retain legacy controls.",
      "expected": "Targeted snapshot and insertion share the native disconnect gate; disconnected attempts cannot reconnect; mock OAuth URL carries the stored client ID and callback commits target 77. Legacy flow remains available.",
      "check": "Affected GitHub race selection in Verification; first reproduce both missing-lock and missing-client-ID failures.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "review-recovery-docs",
      "ac": [
        "AC-INTEGRATIONS-GITHUB-AUTHENTICATION-003.4",
        "AC-INTEGRATIONS-GITHUB-AUTHENTICATION-003.7"
      ],
      "owner": "02-review-improvements",
      "setup": "Existing ten-minute state expiry and older disconnect implementation; task 01 persistence command block.",
      "action": "Inspect rollback instructions against expiry/consume behavior; execute DSN guard with absent and unexported fixture values in isolated shells; validate docs/specs.",
      "expected": "Rollback waits out all target state before old binary serves; absent DSN aborts and unexported DSN reaches child; documentation validators pass.",
      "check": "Verification commands and source inspection captured in review-docs.log.",
      "surfaces": [],
      "risk": "standard",
      "cadence": "early"
    }
  ]
}
```

## Verification

With KANDEV_TEST_POSTGRES_DSN exported for the task-owned disposable PostgreSQL container:

```bash
(cd apps/backend && mise exec -- go test -trimpath -race -tags fts5 ./internal/github -run '^Test(AppInstallation|OAuthFlow|PersonalAuth|ExistingAppInstallation|EnterpriseMockAppRuntime|PostgresStoreSchemaReplay|PostgresTeamManagedSchemaUpgradeAndReplay|PublicInstallationCallback)' -count=1 -v -timeout=10m)
mise exec -- make -C apps/backend build-kandev
bash scripts/lint-go-changed apps/backend/internal/github/service_app_auth.go apps/backend/internal/github/mock_app_runtime.go apps/backend/internal/github/existing_installation_start_test.go
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
mise exec -- node scripts/validate-public-docs.mjs
mise exec -- node --test scripts/validate-public-docs.test.mjs
```

Inspect rollback guidance against appInstallationStateTTL and ConsumeBound. Execute the task 01 command prefix in isolated bash children with missing and shell-only DSNs; assert failure before a sentinel child and successful export respectively. Reuse unchanged persistence conformance evidence: this correction changes no schema or persistence owner. Hosted CI and actual GitHub delivery remain unverified.

## Files likely touched

The scenario inputs name the correction files and directly overlapping owners.

## Dependencies

Existing task 01 implementation is committed at the reviewed head. No code dependency or new runtime is introduced.

## Risks

Do not acquire the workspace gate recursively or hold it through provider calls. Only start's local snapshot/persistence is serialized. Older versions retain the database, so rollback safety requires expiry before serving the older binary.

## Parallelism

`sequential`

## Inputs

[Plan](plan.md), [design](../../specs/integrations/system-design/github-existing-installation.md), and [PR reviews](https://github.com/kdlbs/kandev/pull/6092).

## Results

Completed the single authorized improvement batch. Native targeted starts now serialize snapshot through flow insertion with disconnect, and mock OAuth uses the stored client ID. Both defects failed before correction; the focused corrected race run passed in 2.294s and the combined affected race suite passed in 4.857s with real PostgreSQL and no skips. Backend build, correction-file lint (0 issues), spec/public docs validation (63 tests), and DSN fail-fast/export checks passed. Existing independent reviewers accepted the delta. Rollback instructions require one compatible backend and a full ten-minute stopped-backend drain before an older binary uses the retained database. No new schema, runtime, dependency or deployment change was introduced.

The Greptile summary-only lint allegation provided no rule or line and was not reproduced by the repository lint. CodeRabbit and Greptile findings are addressed in this batch; cubic quota, skipped OpenCode, absent Claude and held hosted workflows remain limitations. No second improvement round or merge is authorized.

```json
[
  {
    "id": "review-start-lifetime",
    "attempt": 1,
    "revision": "08d3288f0046e1c2a545dd47668e31ef5d4a0639+task-owned-correction-diff",
    "digest": "4e07e1df5f06d222ddc3416f5e8ec70f643bb4cc1e5585012fbbf5ffdd0d8460",
    "observed": "Native gate excluded disconnect at snapshot/insertion, disconnect invalidated callback, and registered mock OAuth code/state completion persisted target77; adjacent legacy/host controls pass.",
    "evidence": [
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-race.log",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-verification-summary.json",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-red.log",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-docs.log",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-build.log",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-lint.log"
    ],
    "sha256": {
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-race.log": "f37643062896b3de15aca0b77c8d7c985e8b9d9fd14a2df24954ee438a987ffd",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-verification-summary.json": "a46bb71b08900f57850f46517f515f7243fbd68c7f04198537d18119ba15646f",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-red.log": "f294137b0f2b39458c0a0897377c7ee1fd994f9dbd95ddfa69130bb5f0e88c22",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-docs.log": "a6bae22123723aa49a8d035999dd5c82ea671cfe8433ad719f9b5656e24ae116",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-build.log": "0b742987b6b98f9960925d38d0cdb70b325a57fb59bafd899d398841bc470e51",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass"
  },
  {
    "id": "review-recovery-docs",
    "attempt": 1,
    "revision": "08d3288f0046e1c2a545dd47668e31ef5d4a0639+task-owned-correction-diff",
    "digest": "4e07e1df5f06d222ddc3416f5e8ec70f643bb4cc1e5585012fbbf5ffdd0d8460",
    "observed": "DSN guard aborted before child when absent and exported shell-only value; rollback procedure inspected against TTL/consume rejection; spec/public docs validators and63tests passed.",
    "evidence": [
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-race.log",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-verification-summary.json",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-red.log",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-docs.log",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-build.log",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-lint.log"
    ],
    "sha256": {
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-race.log": "f37643062896b3de15aca0b77c8d7c985e8b9d9fd14a2df24954ee438a987ffd",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-verification-summary.json": "a46bb71b08900f57850f46517f515f7243fbd68c7f04198537d18119ba15646f",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-red.log": "f294137b0f2b39458c0a0897377c7ee1fd994f9dbd95ddfa69130bb5f0e88c22",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-docs.log": "a6bae22123723aa49a8d035999dd5c82ea671cfe8433ad719f9b5656e24ae116",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-build.log": "0b742987b6b98f9960925d38d0cdb70b325a57fb59bafd899d398841bc470e51",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass"
  },
  {
    "id": "review-start-lifetime",
    "attempt": 2,
    "revision": "08d3288f0046e1c2a545dd47668e31ef5d4a0639+task-owned-correction-diff",
    "digest": "917fbc37a6afc3799797d7f15679119f5e6ad592bad3680dc443438ed7b6fb45",
    "observed": "Native gate excluded disconnect at snapshot/insertion, disconnect invalidated callback, and registered mock OAuth code/state completion persisted target77; adjacent legacy/host controls pass.",
    "evidence": [
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-race.log",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-verification-summary.json",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-red.log",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-docs.log",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-build.log",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-lint.log"
    ],
    "sha256": {
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-race.log": "f37643062896b3de15aca0b77c8d7c985e8b9d9fd14a2df24954ee438a987ffd",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-verification-summary.json": "a46bb71b08900f57850f46517f515f7243fbd68c7f04198537d18119ba15646f",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-red.log": "f294137b0f2b39458c0a0897377c7ee1fd994f9dbd95ddfa69130bb5f0e88c22",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-docs.log": "a6bae22123723aa49a8d035999dd5c82ea671cfe8433ad719f9b5656e24ae116",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-build.log": "0b742987b6b98f9960925d38d0cdb70b325a57fb59bafd899d398841bc470e51",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Declared the previously validated release-note file in package inputs; no behavior, test, documentation procedure or evidence change."
  },
  {
    "id": "review-recovery-docs",
    "attempt": 2,
    "revision": "08d3288f0046e1c2a545dd47668e31ef5d4a0639+task-owned-correction-diff",
    "digest": "917fbc37a6afc3799797d7f15679119f5e6ad592bad3680dc443438ed7b6fb45",
    "observed": "DSN guard aborted before child when absent and exported shell-only value; rollback procedure inspected against TTL/consume rejection; spec/public docs validators and63tests passed.",
    "evidence": [
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-race.log",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-verification-summary.json",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-red.log",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-docs.log",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-build.log",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-lint.log"
    ],
    "sha256": {
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-race.log": "f37643062896b3de15aca0b77c8d7c985e8b9d9fd14a2df24954ee438a987ffd",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-verification-summary.json": "a46bb71b08900f57850f46517f515f7243fbd68c7f04198537d18119ba15646f",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-red.log": "f294137b0f2b39458c0a0897377c7ee1fd994f9dbd95ddfa69130bb5f0e88c22",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-docs.log": "a6bae22123723aa49a8d035999dd5c82ea671cfe8433ad719f9b5656e24ae116",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-build.log": "0b742987b6b98f9960925d38d0cdb70b325a57fb59bafd899d398841bc470e51",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Declared the previously validated release-note file in package inputs; no behavior, test, documentation procedure or evidence change."
  }
]
```
