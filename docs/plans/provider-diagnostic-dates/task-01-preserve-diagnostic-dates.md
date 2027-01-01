---
id: "01-preserve-diagnostic-dates"
title: "Preserve standalone dates during local path redaction"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-PROVIDER-DIAGNOSTIC-DATES-001
acceptance_criteria:
  - AC-PLATFORM-PROVIDER-DIAGNOSTIC-DATES-001.1
  - AC-PLATFORM-PROVIDER-DIAGNOSTIC-DATES-001.2
  - AC-PLATFORM-PROVIDER-DIAGNOSTIC-DATES-001.3
  - AC-PLATFORM-PROVIDER-DIAGNOSTIC-DATES-001.4
  - AC-PLATFORM-PROVIDER-DIAGNOSTIC-DATES-001.5
system_design:
  - ../../specs/platform/system-design/provider-diagnostic-dates.md
---

# Task 01: Preserve standalone dates during local path redaction

## Acceptance

- `redactLocalPaths` keeps standalone `YYYY-MM-DD` and slash dates verbatim.
- Hyphen-joined slash dates in one token stay verbatim.
- A date inside a path, or adjacent to a path separator, is redacted with the path.
- The placeholder prefix never collides with the input and never leaks.

## Verification

```bash
cd apps/backend && go test -trimpath -tags fts5 ./internal/common/securityutil/ ./internal/agentctl/types/streams/
```

```bash
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Completion report

- Golden cases added to `TestSanitize_RedactionsGolden` for a standalone reset
  date, adjacent slash dates, and a date inside a path.
- Results:
  - From `apps/backend/`, `go test -trimpath -tags fts5 ./internal/common/securityutil/ ./internal/agentctl/types/streams/` passed.
  - From the repository root, `python3 scripts/list-docs.py validate` passed (476 decisions and 2,176 specifications).
  - From the repository root, `python3 scripts/lint-spec-files.py --all` passed.
  - From the repository root, `git diff --check` passed.
- Blockers: none.

## Files likely touched

- `apps/backend/internal/common/securityutil/sanitize.go`
- `apps/backend/internal/common/securityutil/sanitize_test.go`
