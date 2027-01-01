---
id: "02-register-work"
title: "Register and surface agent work"
status: done
wave: 2
depends_on: ["01-chat-cards"]
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-CHAT-PR-002
acceptance_criteria:
  - AC-INTEGRATIONS-CHAT-PR-002.1
  - AC-INTEGRATIONS-CHAT-PR-002.2
  - AC-INTEGRATIONS-CHAT-PR-002.3
system_design:
  - ../../specs/integrations/system-design/chat-pr-links.md
---

# Register and surface agent work

## Summary

Adapt the URL input and agent guidance from #4808. Resolve workspace identity on the server, persist an observation source in github_task_prs, protect read-only operations and project the linked set through useTaskPR. Update explicit MCP specs and public tool documentation.

## In scope

Implement UI-02 and its unit and browser scenarios in the [plan](plan.md#tests).

## Out of scope

Message admission, repository attachment and historical registration.

## Acceptance

- Tool discovery and guidance cover confirmed work, failures and final reconciliation.
- Two authorized repositories produce two entries across retries and restart. Denied or ambiguous targets produce none.
- Unlink survives replay. Observation grants no automation, comparison or write authority.

## ASCII UI preview

[Combined preview](plan.md#ascii-ui-preview)

### UI-02 Task header after registration

```text
[2 PRs v]
  kdlbs/kandev #5887   Open
  kdlbs/landing #199   Open
```

Reuse the task menu and phone disclosure. Each row opens the matching PR.
After unlink the existing single shortcut remains. Verify AC-INTEGRATIONS-CHAT-PR-002.2
and AC-INTEGRATIONS-CHAT-PR-002.3 with the menu open and after reload.

## Verification

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm run typecheck)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
(cd apps/backend && go test -trimpath -tags fts5 ./internal/sysprompt ./internal/mcp/server ./internal/mcp/handlers ./internal/github ./internal/backendapp ./internal/orchestrator)
(cd apps && pnpm --filter @kandev/web exec vitest run components/github/pr-topbar-button)
node scripts/validate-public-docs.mjs
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/chat/task-pr-observations.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/chat/mobile-task-pr-observations.spec.ts)
```

## Files likely touched

- `apps/backend/internal/sysprompt/sysprompt.go`
- `apps/backend/internal/mcp/server/server.go`
- `apps/backend/internal/mcp/handlers/task_change_request.go`
- `apps/backend/internal/github/store.go`
- `apps/backend/internal/github/service_task_pr_detach.go`
- `apps/backend/internal/github/service_pr_unwatched.go`
- `apps/web/components/github/pr-topbar-button.tsx`
- `docs/public/automation-and-mcp.md`

## Dependencies

01-chat-cards supplies the replay and unlink fixture.

## Risks

Branch detection may race with registration or restore a detached association. Test source preservation and suppression across restart.

## Parallelism

sequential

## Inputs

[Design](../../specs/integrations/system-design/chat-pr-links.md) and [test mapping](plan.md#tests).

## Results

Implemented Work Order 02.

- Extended `manage_task_change_request_kandev` with observation-only URL input
  bound to the calling task, unique authorized workspace repository resolution
  including repositories outside the task checkout, base repository and PR
  verification through the workspace-scoped personal-read client, post-fetch
  authority rechecks, structured `linked`/`already_linked`/`suppressed`/
  `unavailable` outcomes, and idempotent `observation` source persistence in
  `github_task_prs`.
- Excluded observations from comparison selection, automation targeting and
  fan-out, workflow triggers and launch gates, fork CI approval, watch and
  ownership reconciliation, and branch discovery short-circuiting. Preserved
  status refresh, authorized reads, and unlink while filtering revoked
  workspace access on reads.
- Added gated agent guidance in `sysprompt`/`kandev-context`, updated MCP specs
  and public documentation, and added backend service, coordinator, MCP,
  sysprompt, and desktop/mobile browser coverage for registration, reload,
  link-set verification, skipping a background PR, and unlinking one entry.
- Hardened follow-up: observation fetches resolve the selected client under the
  URL host, carry the credential fence through the commit lock, preserve active
  links when resolution fails, and atomically adopt active observations from
  legitimate watches while keeping detached tombstones suppressed.
- Verified backend Go packages, web typecheck, targeted Vitest including
  `pr-topbar-button` (6 tests), changed-file Oxlint, i18n checks, docs
  validation, and the chromium/mobile-chrome `task-pr-observations` Playwright
  specs.
