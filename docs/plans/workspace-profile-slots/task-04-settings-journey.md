---
id: "04-settings-journey"
title: "Configure credentials on desktop and phone"
status: in_progress
wave: 4
depends_on:
  - 03-provider-delivery
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-PROFILE-SLOTS-001
  - REQ-WORKSPACES-PROFILE-SLOTS-002
  - REQ-WORKSPACES-PROFILE-SLOTS-003
  - REQ-WORKSPACES-PROFILE-SLOTS-004
acceptance_criteria:
  - AC-WORKSPACES-PROFILE-SLOTS-001.1
  - AC-WORKSPACES-PROFILE-SLOTS-001.2
  - AC-WORKSPACES-PROFILE-SLOTS-001.3
  - AC-WORKSPACES-PROFILE-SLOTS-002.1
  - AC-WORKSPACES-PROFILE-SLOTS-002.6
  - AC-WORKSPACES-PROFILE-SLOTS-003.2
  - AC-WORKSPACES-PROFILE-SLOTS-004.1
  - AC-WORKSPACES-PROFILE-SLOTS-004.2
  - AC-WORKSPACES-PROFILE-SLOTS-004.3
  - AC-WORKSPACES-PROFILE-SLOTS-004.4
system_design:
  - ../../specs/workspaces/system-design/workspace-profile-slots.md
---

# Task 04: Configure credentials on desktop and phone

## Summary

Make the native slot contract usable from Profile Settings and Workspace Settings on desktop and phone. Publish user/API documentation in the source tree and prove the configuration-to-receiver journey in the existing browser harness.

## In scope

- Profile env/provider source control; Workspace Settings Profile credentials navigation and grouped declared-input rows; existing domain hooks/state/API clients and safe capability projections.
- Slot declaration can save without workspace binding or global discovery success. Binding picker filters ownership/eligibility, handles unavailable selections, preserves drafts, sends changed entries only, and reacts to revision conflicts without resurrection.
- Automation editor shows workspace-controlled input and incompatible saved personal choice with explicit creator-removal action; existing direct-default override behavior remains.
- Desktop/phone parity, all locales, error focus/known-unsent behavior, nonempty deferred catalogs and workspace-switch races. Docs-maintainer workflow for public secrets/team/profile/executor/automation/API guides, copy/import/downgrade limits; no deployment claims.

## Out of scope

Live configuration/deployment, schedules, live provider calls, secret-value display, and new credential owners.

## Acceptance

1. A manager declares native env/provider slots, binds Search/Data differently, and a collaborator without personal credentials runs repository-free synthetic receiver tasks/automations. Unauthorized binding calls remain denied server-side.
2. Desktop and 320px phone can configure, replace, remove, and recover from unavailable/conflicting choices. Long names, keyboard/focus return, loading/denied states, existing A plus saved B async catalog, and changed workspace are exercised.
3. User/API docs match actual behavior; exact targeted/canonical browser outcomes, typecheck/lint, public-doc and spec checks are recorded independently. Local success does not imply live Kubernetes/provider acceptance.

## ASCII UI preview

Use [UI-01 through UI-04](plan.md#ascii-ui-preview). Structure is required; copy is illustrative and must be localized.

```text
Desktop: OPENAI_API_KEY  [Workspace-provided v]
Search > Profile credentials
Agent: Shared Codex
OPENAI_API_KEY          [openai-search (Org) v] [Remove]
Shared settings bar: [Reset] [Save changes]

Phone: < Search / Profile credentials
Agent: Shared Codex
OPENAI_API_KEY
[openai-search (Org) v]
[Remove]
Shared settings bar: [Reset] [Save changes]
       [Choose credential drawer]
```

Phone inline rows and a single short picker drawer share desktop state; use 44px hitboxes, one page scroll owner, safe-area-aware drawer, contained long names, visible/focused errors and draft preservation. AC 004.1/004.2 govern loading/denied/unavailable/conflict states in UI-04. Inspect actual phone rendering, not just click success.

## Verification

Run each command from repository root through the indicated subshell. The focused command names the maintained changed suites. Install workspace dependencies once in this fresh worktree before the first package command.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm test hooks/domains/settings/use-workspace-profile-bindings.test.tsx components/settings/workspaces/workspace-profile-credentials.test.tsx components/settings/profile-edit/workspace-slot-env.test.ts components/settings/agent-profile-page-state.test.ts 'app/settings/agents/[agentId]/agent-save-helpers.test.ts' components/automations/automation-workspace-slot.test.tsx)
(cd apps/web && pnpm run typecheck && pnpm run lint)
(cd apps/web && pnpm e2e:run --host --shards 1 --project auth -- --grep 'workspace profile slots')
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome -- --grep 'workspace profile slots')
make test-e2e
node scripts/validate-public-docs.mjs
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
git status --short -- docs/plans/workspace-profile-slots docs/specs/workspaces docs/decisions/2026-12-09-workspace-profile-slot-identity.md
```

Add `e2e/tests/auth/workspace-profile-slots.spec.ts` and `mobile-workspace-profile-slots.spec.ts`, using existing authenticated Org/Shared fixtures and a synthetic failing-on-wrong-value receiver. Cover source persistence, actual collaborator launch, creator choice conflict/removal, no-workspace status, reload after denied launch, and phone mutation flow. Assert route/content ready before accessibility checks; reuse existing harness/accessibility helpers or add a route-scoped adapter within it where missing, without new app runtime.

After stable focused checks run canonical `make test-e2e` once, serially and with existing worker limits. Record failure/incomplete evidence as such; investigate relevant failures and reproduce apparent baseline failures only as needed. Do not repeat broad tests merely for telemetry. Validate work-order requirement/design cross-references with the existing `.github/scripts/pr-docs.cjs` coverage evaluator in a read-only local harness; do not publish a status or invent a PR.

## Files likely touched

- `apps/web/components/settings/profile-edit/`, provider controls and profile draft/save comparisons; `components/settings/workspaces/`, data-driven workspace tabs, automation credential controls.
- `apps/web/hooks/domains/`, `lib/state/`, native API clients/types, locale catalogs and authenticated browser fixtures/tests.
- `docs/public/` relevant owning guides/coverage and native API documentation, requirement/design/work-order status/results.

## Dependencies

Task 03. Read the upstream mobile-parity and docs-maintainer skills and current public docs before edits. Follow the technical-docs writing skill for public/API prose.

## Risks

Existing profile equality/DTO round-trips can strip new fields; denied catalogs may be mistaken for empty lists; stale saves may resurrect bindings. Async tests must start with existing data and wait for causal native save/read completion, not arbitrary timing.

## Parallelism

`sequential`

## Inputs

Requirements 001-004, combined [previews and evidence matrix](plan.md), `workspace-settings-shell.tsx`, env editor, native SettingsRow primitives, mobile picker/automation exemplars, step-2 async catalog review.

## Results

Implemented native source controls, workspace Profile credentials navigation, metadata-only API client/domain hook, manager picker/removal, non-manager summaries, preserved drafts/conflicts, and automation creator choice removal. All eight locale catalogs and the public Agent/Executor/team/security/automation/API guides are updated.

Affected unit tests passed, including delayed nonempty catalogs, workspace switching, denial, env rename, server-assigned IDs, provider destination changes and later edits during a pending save, and Executor save/re-save revision handling. Full frontend lint/typecheck/localization checks passed. The final test-only Axe addition passed scoped ESLint/Prettier and full typecheck.

Final native desktop slot journeys passed 3/3 within canonical auth (4.9s/2.7s/1.9s); final 320px phone journeys passed 3/3 (22.5s total). Both include the existing native Axe scan after route content and controls are visible, enforcing the upstream no-critical-violations convention. Prior inspected desktop/phone screenshots verify contained long labels and touch targets. Full APCA/WCAG conformance is not claimed; see the explicit signal decision in the plan.

Canonical `make test-e2e` was executed against final stable source: routing 9 passed; auth 72 passed/4 failed/2 skipped; Chromium reported 14 passed/2 failed out of 3,572 scheduled before the failed broad run was stopped. Remaining desktop, full mobile and containers are unrun. Automation no-secret completion and MCP worktree-reset failures were each reproduced on a clean exact upstream baseline with fresh native artifacts. Other fixture/platform/layout failures are documented in the plan and are not independently baseline-reproduced. Global verification remains failed/incomplete; the focused journeys do not establish a green repository suite.

Public docs validation passed (59 pages), spec cross-references and all-four-work-order coverage passed, and whitespace checks include new files. No hosted or live deployment behavior is established.
