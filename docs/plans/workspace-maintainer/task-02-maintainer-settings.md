---
id: "02-maintainer-settings"
title: "Expose maintainer settings and team resource controls"
status: in_progress
wave: 2
depends_on:
  - "01-implementation"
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

# Expose maintainer settings and team resource controls

## Outcome and scope

Deliver the frontend half of [the plan](plan.md) after [the backend/API work order](task-01-implementation.md). Own `apps/web` role/types, settings controls, localization, component tests, authenticated desktop/phone tests, and the public team-access guide. Consume the backend role, scopes, `team_managed`, and `can_manage` contract; do not implement a second permission owner in the browser.

Backend PR #5829 landed on `main`. The frontend PR uses the API from that merge.

## Acceptance conditions

1. Direct and unit role selectors offer maintainer; all user-facing copy remains localized across supported catalogs.
2. Team/protected resource controls reflect server authority on desktop and phone, retain existing forms and confirmations, and preserve native API denials.
3. Component and static checks pass. The authenticated desktop and phone journeys pass with the backend API from `main`.

## ASCII UI preview

UI-01 and UI-02 follow [the combined preview](plan.md#ascii-ui-preview). Production copy comes from locale catalogs.

```text
Workspace team access
  Team member                   [Maintainer v]

Team resource
  Team-managed configuration
  [Edit] [Delete]

Protected resource
  Managed by the workspace owner
```

Desktop and phone share authority rules and existing forms. Phone retains its action and deletion-confirmation controls. The preview maps to AC-AUTH-ROLES-AND-SCOPES-002.1 through .3 and the component/browser regressions.

## Verification and results

Run from the repository root:

```sh
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run --maxWorkers 2 components/gitlab/gitlab-settings.test.tsx components/gitlab/gitlab-credentials-save.test.tsx components/jira/jira-settings.test.tsx components/jira/jira-action-bar.test.tsx components/jira/integration-action-authority.test.tsx components/linear/linear-settings.test.tsx components/sentry/sentry-instance-card.test.tsx components/sentry/sentry-settings.test.tsx components/sentry/sentry-instance-form.test.tsx components/sentry/sentry-form-authority.test.tsx components/settings/secrets-settings.test.ts components/settings/workspaces/mcp-definition-form.test.tsx lib/types/team-access.test.ts lib/auth/workspace-resource-management.test.ts)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm run i18n:pseudo && pnpm run i18n:check)
(cd apps/web && pnpm exec oxlint -c oxlint.config.mjs --deny-warnings components/gitlab/gitlab-settings.tsx components/jira/jira-action-bar.tsx components/jira/jira-settings.tsx components/linear/linear-action-bar.tsx components/linear/linear-settings.tsx components/sentry/sentry-settings.tsx components/sentry/sentry-instance-form.tsx)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
node scripts/validate-public-docs.mjs
```

The browser commands below run from `apps/web` on the combined backend/UI tree, after a fresh managed build. The original unchanged combined source passed 175 component tests across 21 suites and authenticated browser journeys with:

```sh
maintainer_capture_dir="$(mktemp -d "${TMPDIR:-/tmp}/maintainer-captures.XXXXXX")"
CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --shards 1 --project auth tests/auth/workspace-maintainer.spec.ts
cp -R .pr-assets "$maintainer_capture_dir/desktop"
CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --no-build --shards 1 --project mobile-chrome tests/auth/mobile-workspace-maintainer.spec.ts
cp -R .pr-assets "$maintainer_capture_dir/phone"
```

Those desktop/phone checks passed once each against the combined backend/UI source, not an old-backend UI-only checkout. The direct-role downgrade mutation failed at the missing Add secret control and was restored before final passes. Three screenshots show synthetic team/protected metadata and phone delete cancellation. Re-run the affected journeys on the combined tree after relevant review changes and after backend integration; recapture affected viewports when rendered behavior changes.

Use `python3 scripts/list-docs.py validate`, `python3 scripts/lint-spec-files.py --all`, `node scripts/validate-public-docs.mjs`, and the native documentation/UI-evidence predicates. The earlier local checks cover the work order's affected settings and role paths.

The full-review follow-up passes 78 tests across the 13 listed suites, native typecheck, locale/static checks, and public docs validation after merging upstream `4f2e0673`. Dirty tracking and Reset remain independent of save authority; queued callbacks use native deferred cancellation. Desktop/phone authority-loss and Reset journeys passed before the final queued-save correction; final-commit recapture is pending and will be linked in the PR. See [Task 03](task-03-review-feedback.md#follow-up-verification-results) for the latest verification and limits.

The third review repair extends draft protection to MCP definitions and passes 82 tests across the 14 listed suites, native typecheck, and scoped lint. Its real coordinator test protects Reset/beforeunload and queued saves after revocation. See the PR description for browser captures and hosted review evidence.

## Verification after backend integration

The desktop and Pixel 5 maintainer journeys passed after PR #5829 landed. Each Playwright project passed one test with retries disabled. The French catalog includes the role label, both management notices, and the GitLab token prompt.

Run these commands from the repository root:

```sh
CI=true GOMAXPROCS=4 pnpm --dir apps/web e2e:run --host --project auth \
  tests/auth/workspace-maintainer.spec.ts -- --retries=0
CI=true pnpm --dir apps/web e2e:run --host --no-build --project mobile-chrome \
  tests/auth/mobile-workspace-maintainer.spec.ts -- --retries=0
pnpm --dir apps/web run i18n:check
pnpm --dir apps/web run typecheck
```

The locale, TypeScript, catalog, specification, and public documentation checks passed. The documentation coverage validator accepts this work order for all 32 applicable paths.

## Browser checks after integration

The first hosted run with the backend found two interaction failures. The task creation dialog now owns outside pointer blocking while its split menu is open. The phone Tasks count tooltip uses the navigation drawer's close action so one Escape closes the drawer and returns focus to its opener. These changes restore the task creation and [phone navigation](../../specs/ui/system-design/unified-mobile-navigation.md) contracts.

The desktop regression passed three runs. All nine phone tests passed, including reopening Tasks after Escape, the workspace count, and remote repository options. Both commands ran with retries disabled against a fresh browser build.

```sh
make build-web-e2e
CI=true pnpm --dir apps/web e2e:run --host --no-build --project chromium \
  tests/task/remote-repository-options.spec.ts -- --retries=0 --repeat-each=3
CI=true pnpm --dir apps/web e2e:run --host --no-build --project mobile-chrome \
  tests/layout/mobile-navigation-tasks.spec.ts tests/layout/mobile-workspace-running-counts.spec.ts \
  tests/task/mobile-remote-repository-options.spec.ts -- --retries=0
```

## Browser QA of workspace access

On a 320-pixel phone, Team access displays the member name above the role and management actions. The role picker and both actions have at least 44 pixels of touch height. The desktop uses a single row when the controls fit.

The workspace and organization unit pickers assign maintainer access through the live API. The unit list uses the same translated role labels as its picker. Viewers can read workspace defaults. A maintainer can change them. If configuration access is withdrawn with an open draft, Save leaves the draft pending and Reset remains available.

The authenticated Playwright journeys cover role assignment, the narrow phone layout, viewer controls, and protected and team credentials. The workspace save integration test pauses a group save and revokes configuration access before the workspace callback starts.

```sh
make build-web-e2e
CI=true pnpm --dir apps/web e2e:run --host --no-build --project auth \
  tests/auth/workspace-maintainer.spec.ts -- --retries=0
CI=true pnpm --dir apps/web e2e:run --host --no-build --project mobile-chrome \
  tests/auth/mobile-workspace-maintainer.spec.ts -- --retries=0
```
