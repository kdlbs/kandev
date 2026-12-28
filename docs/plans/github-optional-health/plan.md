---
created: 2026-12-28
status: implemented
requirements:
  - REQ-INTEGRATIONS-GITHUB-CONNECTION-HEALTH-001
system_design:
  - ../../specs/integrations/system-design/github-connection-health.md
legacy_specs: []
---
# Implementation plan: Optional GitHub health

## Overview

Fix [issue 6374](https://github.com/kdlbs/kandev/issues/6374) in one vertical work
order, keeping the health projection and its setup consumer consistent.

## Evidence and root cause

Read-only trace: `GitHubChecker.Check` branches on Active == 0 regardless of
configured count. `TestGitHubChecker_NotAuthenticated` explicitly expects a warning
for the zero-value snapshot. `useGitHubAuthCheck` in the dialog uses only issue IDs.
The store already excludes unconfigured workspaces and orphan connection rows.
The smallest reproduction is the existing zero-value checker fixture; the planned
zero-issue assertion will fail against current code. No failing test or rendered
reproduction has been run during analysis.

## Scope

Include the optional integration requirement, one-read health metadata projection,
consumer gating and desktop/phone regressions. Exclude credentials, migrations,
workspace selection, provider policy and unrelated UI changes. Publication is
deferred to the assigned PR step.

## Technical approach

Follow the [design](../../specs/integrations/system-design/github-connection-health.md).
Change the health checker/service/types and frontend health type, extract the
dialog auth fetch into a system hook, and reuse existing setup UI. No dependency
or endpoint is needed. The aggregate is advisory; backend access checks remain.

## ASCII UI preview

```text
UI-01: Settings > System > Status; no GitHub configured, other checks pass.
Before: Health [1 issue]  GitHub not authenticated
After:  Health [healthy] No GitHub setup issue

UI-02: Improve Kandev opened without GitHub (including skip-intro).
[Improve Kandev]
[GitHub setup guidance]
[Configure GitHub] [Cancel]
Contribution submission unavailable until setup is satisfied.
```
Both views retain current desktop and phone composition. Phone Health appears in
the existing Settings Status page and conditional navigation-sheet Health issues row; the dialog keeps its current bounded scrolling region.
Text is illustrative; reuse localized production copy. Structural requirements
are no setup-only health issue and a reachable setup action before contribution.
UI-01 covers AC .1/.2/.4; UI-02 covers AC .3/.4.

## Tests

Extend `checks_test.go` zero-configuration case and existing degraded, all-broken,
status-failure and rate-limit cases. Extend `service_test.go` with metadata and
single-read assertions. Extend `improve-kandev-dialog.test.tsx` for explicit
not_configured, unusable, legacy payload, mixed state and saved skip-intro.
Each case covers a distinct state or compatibility failure, not implementation shape.

## E2E tests

Extend existing `system-health-dialog.spec.ts`, `mobile-system-health-dialog.spec.ts`
and `improve-kandev.spec.ts`. Extend existing `mobile-improve-kandev.spec.ts`
for the phone setup journey. Use chromium and mobile-chrome respectively.
Include a real local backend empty snapshot read to avoid proving only mocked data.
Mock connection failures where external credentials would otherwise be needed.
No live GitHub credentials are required; provider authorization is unchanged.

## Work orders

- [x] [Task 01: Separate optional health from setup readiness](task-01-optional-health.md)

## Verification results

- `go test -trimpath ./internal/health -run 'TestGitHubChecker|TestRunChecks' -count=1` passed.
- Focused Improve Kandev and auth-hook Vitest run passed: 24 tests across two files.
- `pnpm run typecheck` passed.
- Managed desktop Chromium E2E passed: 21 tests. Managed phone E2E passed: 4 tests.
- Focused screenshot runs passed: two desktop cases and one phone setup case.
- Traditional Chinese, pseudo-locale and locale completeness checks passed.
- Format, specification catalog/lint, public-doc tests/validation and `git diff --check` passed.
- Reviewed UI-01 and UI-02 screenshots on desktop and phone. Proof and captures are in the ignored `apps/web/.pr-assets/` directory.
- Publication is deferred to Open PR.

## Risks

Removing the warning without updating the dialog bypasses setup. Saved intro
preferences and stale responses are the highest-risk paths. New response metadata
must not become authorization or require a second inconsistent status read.

## Decisions

Issue acceptance criteria settle empty, degraded and action-time setup behavior.
Integrations owns the vertical contract. Keep nil/error diagnostics and rate-limit
policy unchanged. Use additive metadata to preserve current aggregate gating;
redesigning bootstrap workspace selection is outside this repair.

## Review corrections

Specify localized fallback fields when no issue exists and preserve both unknown
error branches. Delay bootstrap until current-lifetime auth is ok, including saved
skip-intro; abort stale no-store requests. Include hook tests, reuse the existing
mobile Improve Kandev spec, and run TestRunChecks service regressions. Extend the
same order to locale catalogs, workspace preflight documentation and the operations
guide. These refine the original acceptance criteria without changing ownership.
