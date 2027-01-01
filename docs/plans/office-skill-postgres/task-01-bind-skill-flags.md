---
id: "01-bind-skill-flags"
specification_version: 1
title: "Bind integer skill flags"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-POSTGRES-DOMAIN-STORE-PARITY-001
acceptance_criteria:
  - AC-PLATFORM-POSTGRES-DOMAIN-STORE-PARITY-001.3
  - AC-PLATFORM-POSTGRES-DOMAIN-STORE-PARITY-001.7
system_design:
  - ../../specs/platform/system-design/postgres-domain-store-parity.md
---

# Task 01: Bind integer skill flags

## Summary

Prove the failure on PostgreSQL and share the assertions with SQLite. Convert each Go boolean bound to office_skills.is_system with the existing boolToInt helper.

## In scope

- Follow seat_steps_test.go with TestSkillSystemFlag using newTestRepo and TestPostgresSkillSystemFlag using newAuthorProviderRepo with testutil.OpenIsolatedPostgres and testutil.PostgresDSNFromEnv.
- Wrap skill.IsSystem in CreateSkill, UpdateSkill and UpdateSkillIfRevision. Wrap expected.IsSystem in the latter's WHERE arguments. Preserve argument order.
- Add a release highlight for the PostgreSQL Office skill fix and validate it against the PR branch.

## Out of scope

Schema, model, filtering, sync logic, UI and unrelated repository failures.

## Acceptance

- Create one system and one ordinary skill with distinct slugs in one workspace. GetSkill and the two filtered lists agree on flags and exact IDs after creation and an UpdateSkill content refresh.
- A matching revision updates content. An otherwise identical expected revision with only IsSystem inverted returns false without error and leaves the stored row unchanged.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/office/repository/sqlite/skills.go",
    "apps/backend/internal/office/repository/sqlite/skills_test.go",
    "apps/backend/internal/office/repository/sqlite/base.go",
    "apps/backend/internal/office/repository/sqlite/agents.go",
    "apps/backend/internal/office/repository/sqlite/base_test.go",
    "apps/backend/internal/office/repository/sqlite/author_provider_test.go",
    "apps/backend/internal/testutil/postgres.go",
    ".changelog/pr-5970.json"
  ],
  "scenarios": [
    {
      "id": "skill-flags",
      "owner": "01-bind-skill-flags",
      "ac": ["AC-PLATFORM-POSTGRES-DOMAIN-STORE-PARITY-001.3","AC-PLATFORM-POSTGRES-DOMAIN-STORE-PARITY-001.7"],
      "setup": "Fresh SQLite and isolated PostgreSQL Office repositories",
      "action": "Create both kinds, refresh the system skill, attempt matching and mismatched guarded edits, and validate the PR release note",
      "expected": "Correct IDs and flags in each list, refreshed content persisted, only matching edit applied, and the release note passes validation",
      "check": "Run TestSkillSystemFlag and TestPostgresSkillSystemFlag with independent GetSkill, ListSystemSkills and ListNonSystemSkills reads; run node scripts/release/pr-changelog.mjs validate 5970 ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66 HEAD",
      "surfaces": []
    }
  ]
}
```

## Verification

From the repository root with a disposable PostgreSQL test DSN exported, run the first subshell before and after the fix. Retain the initial pgx int4 error at CreateSkill and verbose passes for both tests. For skill-flags, use a fresh GetSkill snapshot before each guarded edit and a separate proposed copy. Read again after each attempt. Changing only the expected flag isolates a missing predicate from timestamp or content conflicts. Record skipped or missing tests as incomplete. Run the remaining commands after the fix.

```bash
(cd apps/backend && test -n "$KANDEV_TEST_POSTGRES_DSN" && go test -trimpath -race -count=1 -v -run '^Test(Postgres)?SkillSystemFlag$' ./internal/office/repository/sqlite)
(cd apps/backend && go test -trimpath -count=1 -run '^TestSyncSystemSkills_' ./internal/office/skills)
(cd apps/backend && go run ./cmd/sqlguard ./internal)
(cd apps/backend && test -n "$KANDEV_TEST_POSTGRES_DSN" && go test -trimpath -race -count=1 ./internal/persistence/storeconformance)
bash scripts/lint-go-changed apps/backend/internal/office/repository/sqlite/skills.go apps/backend/internal/office/repository/sqlite/skills_test.go
git diff --check
node scripts/release/pr-changelog.mjs validate 5970 ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66 HEAD
```

## Files likely touched

- `.changelog/pr-5970.json`
- `apps/backend/internal/office/repository/sqlite/skills_test.go`
- `apps/backend/internal/office/repository/sqlite/skills.go`

## Dependencies

None.

## Risks

SQLite alone masks the driver mismatch. PostgreSQL timestamp precision can invalidate a revision built from the in-memory insert.

## Parallelism

sequential

## Inputs

[Portable domain stores](../../specs/platform/requirements/postgres-domain-store-parity.md) and [schema and query contracts](../../specs/platform/system-design/postgres-domain-store-parity.md#schema-and-query-contracts). See the repository fixtures in Scenarios.

## Results

```json
[
  {
    "id": "skill-flags",
    "attempt": 1,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66 (dirty workspace)",
    "digest": "2a8601f6673cc7d2dd27ed28d9ae958739e996667b89e060793f8e305a6c64de",
    "observed": "SQLite passed. PostgreSQL reproduced the reported failure at CreateSkill args[13]: pgx could not encode true into int4.",
    "verdict": "fail",
    "evidence": ["~/.cache/kdev-control/runs/office-skill-postgres/skill-flags-before-fix.log"],
    "sha256": {
      "~/.cache/kdev-control/runs/office-skill-postgres/skill-flags-before-fix.log": "e1a4558e936b0b49b802d30370e06a8ec000fb1431d31f99df9a97128775c2c8"
    }
  },
  {
    "id": "skill-flags",
    "attempt": 2,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66 (dirty workspace)",
    "digest": "e05bf7e2d1255459601fc8cd80510d9c20512a5282b7651e3afa3f3d9fffc2f0",
    "observed": "The SQLite and PostgreSQL skill-flag tests passed after conversion. This pass preceded the final AC annotation and full final check run.",
    "verdict": "pass",
    "resolution": "The annotation edit changed the input digest. Attempt 3 reran the full verification set against the final digest.",
    "evidence": ["~/.cache/kdev-control/runs/office-skill-postgres/skill-flags-after-fix.log"],
    "sha256": {
      "~/.cache/kdev-control/runs/office-skill-postgres/skill-flags-after-fix.log": "c2cd217ed4684d2c8d5ef4d9e547b65f4a185baa8c0a8be87b56f65fe95a9182"
    }
  },
  {
    "id": "skill-flags",
    "attempt": 3,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66 (dirty workspace)",
    "digest": "96899ebae2e77f5aadbfa13db4402c6f47d4de3b19a1cb66b2b3ffe35afedb38",
    "observed": "SQLite and PostgreSQL 18 passed independent GetSkill and filtered-list checks, content refresh, matching revision update, and unchanged-row rejection for a flag-only mismatch. System-skill sync, SQL guard, PostgreSQL store conformance, changed-file lint, and git diff checks passed. Visual review is not applicable to this repository-only change.",
    "verdict": "pass",
    "resolution": "The first lint attempt found no installed golangci-lint; the pinned 2.9.0 binary then panicked under the Sprite Go 1.27.3 default. Installed the pinned binary and Go 1.26.0, matching the repository and CI, and reran lint successfully with 0 issues. PostgreSQL package setup also recovered from stale apt metadata; setup and failed attempts are retained below.",
    "commands": [
      "(cd apps/backend && test -n \"$KANDEV_TEST_POSTGRES_DSN\" && go test -trimpath -race -count=1 -v -run '^Test(Postgres)?SkillSystemFlag$' ./internal/office/repository/sqlite)",
      "(cd apps/backend && go test -trimpath -count=1 -run '^TestSyncSystemSkills_' ./internal/office/skills)",
      "(cd apps/backend && go run ./cmd/sqlguard ./internal)",
      "(cd apps/backend && test -n \"$KANDEV_TEST_POSTGRES_DSN\" && go test -trimpath -race -count=1 ./internal/persistence/storeconformance)",
      "PATH=/.sprite/languages/go/versions/1.26.0/bin:$PATH bash scripts/lint-go-changed apps/backend/internal/office/repository/sqlite/skills.go apps/backend/internal/office/repository/sqlite/skills_test.go",
      "git diff --check"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/office-skill-postgres/skill-flags-final.log",
      "~/.cache/kdev-control/runs/office-skill-postgres/skill-flags-final.status",
      "~/.cache/kdev-control/runs/office-skill-postgres/system-skill-sync-final.log",
      "~/.cache/kdev-control/runs/office-skill-postgres/system-skill-sync-final.status",
      "~/.cache/kdev-control/runs/office-skill-postgres/sqlguard-final.status",
      "~/.cache/kdev-control/runs/office-skill-postgres/storeconformance-postgres-final.log",
      "~/.cache/kdev-control/runs/office-skill-postgres/storeconformance-postgres-final.status",
      "~/.cache/kdev-control/runs/office-skill-postgres/lint-project-go.log",
      "~/.cache/kdev-control/runs/office-skill-postgres/lint-project-go.status",
      "~/.cache/kdev-control/runs/office-skill-postgres/lint-toolchain.txt",
      "~/.cache/kdev-control/runs/office-skill-postgres/git-diff-check-final.status",
      "~/.cache/kdev-control/runs/office-skill-postgres/lint-final.log",
      "~/.cache/kdev-control/runs/office-skill-postgres/lint-final.status",
      "~/.cache/kdev-control/runs/office-skill-postgres/lint-after-install.log",
      "~/.cache/kdev-control/runs/office-skill-postgres/lint-after-install.status",
      "~/.cache/kdev-control/runs/office-skill-postgres/lint-install.log",
      "~/.cache/kdev-control/runs/office-skill-postgres/lint-install.status",
      "~/.cache/kdev-control/runs/office-skill-postgres/go-1.26-install.log",
      "~/.cache/kdev-control/runs/office-skill-postgres/go-1.26-install.status",
      "~/.cache/kdev-control/runs/office-skill-postgres/setup-retries.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/office-skill-postgres/skill-flags-final.log": "663a31970bb23bfc2fb9e69c9ce661369bedf93b85b4ca4d0e2e5d72d2783da3",
      "~/.cache/kdev-control/runs/office-skill-postgres/skill-flags-final.status": "bde294368bfed77c2cddf8cec271d398aee9cdbab3b26e1059281bd33adb0120",
      "~/.cache/kdev-control/runs/office-skill-postgres/system-skill-sync-final.log": "5d431836cbf4beb84f3bac60790652f7f031ae2dcf2eabea74ebd23e6884fddf",
      "~/.cache/kdev-control/runs/office-skill-postgres/system-skill-sync-final.status": "bde294368bfed77c2cddf8cec271d398aee9cdbab3b26e1059281bd33adb0120",
      "~/.cache/kdev-control/runs/office-skill-postgres/sqlguard-final.status": "bde294368bfed77c2cddf8cec271d398aee9cdbab3b26e1059281bd33adb0120",
      "~/.cache/kdev-control/runs/office-skill-postgres/storeconformance-postgres-final.log": "54389c598216926080af974aab888fbd965314872af5fb5430c1dca72c20493d",
      "~/.cache/kdev-control/runs/office-skill-postgres/storeconformance-postgres-final.status": "bde294368bfed77c2cddf8cec271d398aee9cdbab3b26e1059281bd33adb0120",
      "~/.cache/kdev-control/runs/office-skill-postgres/lint-project-go.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/office-skill-postgres/lint-project-go.status": "bde294368bfed77c2cddf8cec271d398aee9cdbab3b26e1059281bd33adb0120",
      "~/.cache/kdev-control/runs/office-skill-postgres/lint-toolchain.txt": "83d234ac1fe21a1ac6743bac3f97c09d4599c4dfeece7760a5a896ec41879eb7",
      "~/.cache/kdev-control/runs/office-skill-postgres/git-diff-check-final.status": "bde294368bfed77c2cddf8cec271d398aee9cdbab3b26e1059281bd33adb0120",
      "~/.cache/kdev-control/runs/office-skill-postgres/lint-final.log": "094cdabc2a9bf009f7c3ba441efd7f905839d5cd13de45e98d562f0fd3f4cc9c",
      "~/.cache/kdev-control/runs/office-skill-postgres/lint-final.status": "87acd7ca4c77097615b4d6bbd07a1cf3de014e3c184dd51ab495f5dfe3ebb02b",
      "~/.cache/kdev-control/runs/office-skill-postgres/lint-after-install.log": "3378085efae5933fd255880cbfadd7f4ec4aa38d2e7fb1fdac39c0bfec66cd53",
      "~/.cache/kdev-control/runs/office-skill-postgres/lint-after-install.status": "a996998086076e60cd3917a265e2e96037c226d8bbc4186025c150d595f50b5c",
      "~/.cache/kdev-control/runs/office-skill-postgres/lint-install.log": "ab3c99ff83ac0656aa06410e2b30b4e1168eae1f049e39e386f77c99804927a3",
      "~/.cache/kdev-control/runs/office-skill-postgres/lint-install.status": "bde294368bfed77c2cddf8cec271d398aee9cdbab3b26e1059281bd33adb0120",
      "~/.cache/kdev-control/runs/office-skill-postgres/go-1.26-install.log": "c7be8c3d1b1981f56a84636733b32020cf038338b45cbe0af19d67df3d850429",
      "~/.cache/kdev-control/runs/office-skill-postgres/go-1.26-install.status": "bde294368bfed77c2cddf8cec271d398aee9cdbab3b26e1059281bd33adb0120",
      "~/.cache/kdev-control/runs/office-skill-postgres/setup-retries.txt": "856ac3673c7b813473819d116e5166bf485e1a365c437c7d7b02664d9793889d"
    }
  },
  {
    "id": "skill-flags",
    "attempt": 4,
    "revision": "6a2e595444e7fe770f6ce1d6247747f13068804a (PR release note; package update pending)",
    "digest": "ba9a550c809f3400f2b2b5a40da66eccb15538ef9b0ee32195c1219f8492610d",
    "observed": "The PR #5970 release-note validation passed. The SQLite/PostgreSQL skill-flag checks were not rerun for this digest, and attempt 3 has a different digest.",
    "verdict": "fail",
    "resolution": "CodeRabbit review at PR #5970, head 55e03dd5b8043f67b28bd4ef7f88d11440733682, identified that this attempt did not prove the combined scenario. Reopened the work order and cleared its plan checklist; attempt 5 records a fresh full scenario run.",
    "commands": [
      "node scripts/release/pr-changelog.mjs validate 5970 ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66 HEAD"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/office-skill-postgres/release-validation-pr-5970-attempt1.log",
      "~/.cache/kdev-control/runs/office-skill-postgres/release-validation-pr-5970-attempt1.status"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/office-skill-postgres/release-validation-pr-5970-attempt1.log": "92618f8ac025ad9b0573608bea7d01528a8ff0914a0ef1557690cb62200209fc",
      "~/.cache/kdev-control/runs/office-skill-postgres/release-validation-pr-5970-attempt1.status": "9a271f2a916b0b6ee6cecb2426f0b3206ef074578be55d9bc94f6f3fe3ab86aa"
    }
  },
  {
    "id": "skill-flags",
    "attempt": 5,
    "revision": "55e03dd5b8043f67b28bd4ef7f88d11440733682",
    "digest": "ba9a550c809f3400f2b2b5a40da66eccb15538ef9b0ee32195c1219f8492610d",
    "observed": "Fresh SQLite and PostgreSQL 18.7 runs passed TestSkillSystemFlag and TestPostgresSkillSystemFlag with no skips. The PR #5970 release-note validator also exited successfully.",
    "verdict": "pass",
    "resolution": "Reran the complete scenario after CodeRabbit identified that attempt 4 covered only the release-note check. The implementation inputs were unchanged; this attempt proves the combined scenario for the current digest. The first plan-next check rejected the release validator's empty success output as proof; its failure is retained, a command-and-exit receipt was added, and the final package checks passed.",
    "commands": [
      "(cd apps/backend && test -n \"$KANDEV_TEST_POSTGRES_DSN\" && go test -trimpath -race -count=1 -v -run '^Test(Postgres)?SkillSystemFlag$' ./internal/office/repository/sqlite)",
      "node scripts/release/pr-changelog.mjs validate 5970 ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66 HEAD"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/office-skill-postgres/skill-flags-postgres-attempt5.log",
      "~/.cache/kdev-control/runs/office-skill-postgres/skill-flags-postgres-attempt5.status",
      "~/.cache/kdev-control/runs/office-skill-postgres/release-validation-pr-5970-attempt5.log",
      "~/.cache/kdev-control/runs/office-skill-postgres/release-validation-pr-5970-attempt5.status",
      "~/.cache/kdev-control/runs/office-skill-postgres/plan-next-attempt5-empty-log.log",
      "~/.cache/kdev-control/runs/office-skill-postgres/plan-next-attempt5-empty-log.status"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/office-skill-postgres/skill-flags-postgres-attempt5.log": "45fa10225b13181f2d5a8e849f387f319aa3aa27b164a368f9da2e443eda399d",
      "~/.cache/kdev-control/runs/office-skill-postgres/skill-flags-postgres-attempt5.status": "9a271f2a916b0b6ee6cecb2426f0b3206ef074578be55d9bc94f6f3fe3ab86aa",
      "~/.cache/kdev-control/runs/office-skill-postgres/release-validation-pr-5970-attempt5.log": "c8eb733ae81d5ca856a27ce0b061ee8aace02ebf4a79b6b687857f336a48c93a",
      "~/.cache/kdev-control/runs/office-skill-postgres/release-validation-pr-5970-attempt5.status": "9a271f2a916b0b6ee6cecb2426f0b3206ef074578be55d9bc94f6f3fe3ab86aa",
      "~/.cache/kdev-control/runs/office-skill-postgres/plan-next-attempt5-empty-log.log": "a98c0dcec0d4e11f6afb11a1e2df986b3916e3d9a2e73d1112bb1e5bdc2a5875",
      "~/.cache/kdev-control/runs/office-skill-postgres/plan-next-attempt5-empty-log.status": "4355a46b19d348dc2f57c046f8ef63d4538ebb936000f3c9ee954a27460dd865"
    }
  }
]
```
