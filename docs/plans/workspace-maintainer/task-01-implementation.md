---
id: "01-implementation"
title: "Implement workspace maintainer backend authority"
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

# Implement workspace maintainer backend authority

## Outcome and scope

Implement [the approved plan](plan.md) and [the auth design](../../specs/auth/system-design/workspace-maintainer.md) against [the maintainer requirements](../../specs/auth/requirements/roles-and-scopes.md#req-auth-roles-and-scopes-002-workspace-maintainers). This work order owns direct/inherited roles, authoring scopes, native team-resource authority, persistence/replay, integration service guards, backend regressions, and API contracts. [Task 02](task-02-maintainer-settings.md) owns settings controls/locales, browser tests, and the public role guide.

Keep unrelated workflow permission fixes independent. Preserve existing assignments, protected configuration, runtime eligibility, and transcript permissions. Custom roles, organization-wide authority, deployment, and live shared-dev changes are excluded. The user has authorized commit, push, and ready-for-review publication of the backend and dependent UI PRs after their checks.

## Acceptance conditions

1. Multiple direct or inherited maintainers can independently author and jointly manage team resources while owner-only and protected resource mutations fail through native boundaries.
2. Persisted authority survives upgrade/replay; provisioned credentials reach authorized native automation runs, and unavailable internal integration references cannot become generic agent credentials.
3. Existing clients remain compatible with additive API metadata; native APIs enforce all authority checks independently of whether the new settings UI has landed.

## Verification and results

Affected paths: `apps/backend/internal/{authz,orgunit,task,secrets,agent,integrations,github,gitlab,jira,linear,sentry,backendapp,settingscatalog}`, and the linked contracts. The browser/UI portion is delivered by Task 02. There are no preceding work-order dependencies.

Run from the repository root. Canonicalizing the existing temporary directory avoids macOS path-alias failures and also works on Linux. The focused provider suites exercise the native changed service and HTTP boundaries; the core suite covers authorization, repository persistence, and bootstrap integration.

```sh
export TMPDIR="$(cd "${TMPDIR:-/tmp}" && pwd -P)"
(cd apps/backend && go test -trimpath -tags fts5 -p 2 ./internal/agent/mcpconfig ./internal/agent/runtime/lifecycle ./internal/agent/settings/store ./internal/authz ./internal/backendapp ./internal/github ./internal/gitlab ./internal/integrations/secretadapter ./internal/integrations/workspacescope ./internal/jira ./internal/linear ./internal/orgunit ./internal/secrets ./internal/sentry ./internal/settingscatalog ./internal/task/handlers ./internal/task/repository/sqlite ./internal/task/service)
(cd apps/backend && go run ./cmd/sqlguard ./internal)
git diff --name-only origin/main...HEAD -- '*.go' | xargs bash scripts/lint-go-changed
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
node scripts/validate-public-docs.mjs
```


Local implementation and independent correctness, evidence, and simplicity reviews completed. The plan records passing checks, baseline findings, and external verification limitations. The split preserves backend source from the tested original combined implementation. Authenticated desktop/phone evidence belongs to the combined pair and Task 02, not the unchanged old UI in this backend-only branch. The linked plan records checks and remaining external review limitations; ready-for-review publication is authorized. No deployment or live-provider behavior is established.
