---
id: "01-implementation"
title: "Implement and verify workspace maintainer"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-AUTH-ROLES-AND-SCOPES-002
acceptance_criteria:
  - AC-AUTH-ROLES-AND-SCOPES-002.1
  - AC-AUTH-ROLES-AND-SCOPES-002.2
  - AC-AUTH-ROLES-AND-SCOPES-002.3
  - AC-AUTH-ROLES-AND-SCOPES-002.4
  - AC-AUTH-ROLES-AND-SCOPES-002.5
system_design:
  - ../../specs/auth/system-design/workspace-maintainer.md
---

# Implement and verify workspace maintainer

## Outcome and scope

Implement [the approved plan](plan.md) and [the auth design](../../specs/auth/system-design/workspace-maintainer.md) against [the maintainer requirements](../../specs/auth/requirements/roles-and-scopes.md#req-auth-roles-and-scopes-002-workspace-maintainers). This vertical slice owns direct/inherited roles, authoring scopes, native team-resource authority, persistence/replay, settings controls/locales, and API/public documentation.

Keep unrelated workflow permission fixes independent. Preserve existing assignments, protected configuration, runtime eligibility, and transcript permissions. Custom roles, organization-wide authority, deployment, and live shared-dev changes are excluded. The user has authorized commit, push, and draft PR publication after the contribution-guideline review.

## Acceptance conditions

1. Multiple direct or inherited maintainers can independently author and jointly manage team resources while owner-only and protected resource mutations fail through native boundaries.
2. Persisted authority survives upgrade/replay; provisioned credentials reach authorized native automation runs, and unavailable internal integration references cannot become generic agent credentials.
3. Existing desktop and phone settings controls reflect authority, maintain locale coverage, and have component plus authenticated browser verification with screenshot evidence.

## ASCII UI preview

UI-01 and UI-02 follow [the combined preview](plan.md#ascii-ui-preview); labels are illustrative and production copy remains localized.

```text
Workspace team access
  Team member                   [Maintainer v]

Team resource
  Team-managed configuration
  [Edit] [Delete]

Protected resource
  Managed by the workspace owner
```

Desktop and phone share authority rules and existing forms. Phone retains its existing action and deletion-confirmation controls. The previews map to AC-AUTH-ROLES-AND-SCOPES-002.1 through .3 and the affected component/browser regressions.

## Verification and results

Affected paths: `apps/backend/internal/{authz,orgunit,task,secrets,agent,integrations,github,gitlab,jira,linear,sentry,backendapp,settingscatalog}`, `apps/web` settings/types/locales/E2E, and the linked contracts. There are no preceding work-order dependencies.

Run native focused checks with `go test -trimpath -tags fts5` and relevant package/test arguments; use `-race` for persistence, encrypted credential ownership, dispatch, and lifecycle regressions. Full core verification uses `TMPDIR=/private/tmp go test -trimpath -tags fts5 -p 2 ./internal/task/service ./internal/task/handlers ./internal/task/repository/sqlite ./internal/backendapp` from `apps/backend`. Run changed-package lint through `bash scripts/lint-go-changed <changed-go-files>`, SQL guard with `go run ./cmd/sqlguard ./internal`, and documentation checks with `python3 scripts/list-docs.py validate`, `python3 scripts/lint-spec-files.py --all`, and `node scripts/validate-public-docs.mjs`. Frontend component, lint, typecheck, localization, and focused managed browser commands/results are recorded in the plan.

Local implementation and independent correctness, evidence, and simplicity reviews completed. The plan records passing checks, baseline findings, and external verification limitations. Contribution-guideline corrections are complete. Authenticated desktop and phone browser journeys pass; fresh screenshots show team/protected controls and phone confirmation. The linked plan records exact commands, outcomes, and evidence limitations; draft publication is authorized. No deployment or live-provider behavior is established.
