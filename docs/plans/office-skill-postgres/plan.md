---
created: 2026-12-17
status: implemented
requirements:
  - REQ-PLATFORM-POSTGRES-DOMAIN-STORE-PARITY-001
system_design:
  - ../../specs/platform/system-design/postgres-domain-store-parity.md
legacy_specs: []
---

# Restore PostgreSQL Office skill writes

## Overview

[Issue #5964](https://github.com/kdlbs/kandev/issues/5964) reports that startup and agent backfill fail to insert bundled skills. One work order covers the shared repository boundary. Platform owns [database parity](../../specs/platform/requirements/postgres-domain-store-parity.md). The existing draft [schema and query contracts](../../specs/platform/system-design/postgres-domain-store-parity.md#schema-and-query-contracts) already distinguish numeric fields from SQL booleans.

## Scope

Restore skill creation, refresh and revision checks on PostgreSQL while preserving SQLite behavior. Exclude migrations, sync policy, permissions, new retry logic and UI changes.

## Technical approach

At ebeb80d07, under `apps/backend/internal/office/`, `skills/system_sync.go` calls CreateSkill for missing rows and UpdateSkill for changed bundles. In `repository/sqlite/base.go`, office_skills.is_system is INTEGER. The first insert passes a Go bool at zero-based argument 13. A temporary pgx v5.9.2 probe using pgtype.Map.Encode with Int4OID and BinaryFormatCode reproduced “cannot find encode plan” for both booleans. Integers 1 and 0 encoded successfully.

In `repository/sqlite/skills.go`, reuse boolToInt from agents.go for CreateSkill, UpdateSkill and both sides of UpdateSkillIfRevision. Keep integer filters and bool readback intact. No new helper or dialect branch is needed.

## Tests

For AC-PLATFORM-POSTGRES-DOMAIN-STORE-PARITY-001.3 and AC-PLATFORM-POSTGRES-DOMAIN-STORE-PARITY-001.7, add TestSkillSystemFlag and TestPostgresSkillSystemFlag in `apps/backend/internal/office/repository/sqlite/skills_test.go`. Run identical mixed-row and revision assertions. The PostgreSQL insert should fail before conversion. See the work order for exact commands.

## Work orders

- [x] [Task 01: Bind integer skill flags](task-01-bind-skill-flags.md)

## Verification results

Task 01 completed on the dirty working tree based on `ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66`. The SQLite and PostgreSQL skill-flag tests, system-skill sync tests, SQL guard, PostgreSQL store-conformance suite, changed-file lint, and diff check passed. The pre-fix PostgreSQL failure and resolved toolchain/setup attempts are retained with hashes in [Task 01 Results](task-01-bind-skill-flags.md#results). The umbrella Platform requirement and design remain draft because this repair covers only the Office skill repository slice.

## Risks

Fixing only the insert leaves refresh and guarded edits broken. Omitting the expected flag comparison could permit a stale edit. A skipped PostgreSQL test cannot establish parity.
