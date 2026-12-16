---
id: "04-ui-and-journeys"
title: "Expose Shared MCP policy and verify user journeys"
status: completed
wave: 4
depends_on:
  - "03-automation-validation"
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-SHARED-SECRETS-004
  - REQ-WORKSPACES-SHARED-SECRETS-005
  - REQ-AGENTS-WORKSPACE-MCP-CONFIGURATION-001
  - REQ-AGENTS-WORKSPACE-MCP-CONFIGURATION-004
  - REQ-AGENTS-WORKSPACE-MCP-CONFIGURATION-006
acceptance_criteria:
  - AC-WORKSPACES-SHARED-SECRETS-004.2
  - AC-WORKSPACES-SHARED-SECRETS-005.1
  - AC-WORKSPACES-SHARED-SECRETS-005.2
  - AC-WORKSPACES-SHARED-SECRETS-005.5
  - AC-WORKSPACES-SHARED-SECRETS-005.6
  - AC-WORKSPACES-SHARED-SECRETS-005.7
  - AC-WORKSPACES-SHARED-SECRETS-005.9
  - AC-WORKSPACES-SHARED-SECRETS-005.10
  - AC-AGENTS-WORKSPACE-MCP-CONFIGURATION-001.1
  - AC-AGENTS-WORKSPACE-MCP-CONFIGURATION-004.6
  - AC-AGENTS-WORKSPACE-MCP-CONFIGURATION-004.7
system_design:
  - ../../specs/workspaces/system-design/shared-secrets.md
  - ../../specs/agents/system-design/workspace-mcp-resolution-delivery.md
---

# Task 04: Expose Shared MCP policy and verify user journeys

## Summary

Make Shared ownership, policy, management restrictions, references, and safe failure context visible in existing MCP surfaces. Exercise the user flow through isolated authenticated desktop/phone fixtures and document the intentional compatibility changes.

## In scope

- Reuse secret metadata options and authoritative workspace decisions. Label Shared/policy, provide read-only definitions for non-managers, and protect create/install/edit/delete controls without removing separately authorized selection controls.
- Preserve missing-reference rows, shared Save behavior, current field accessibility, one phone scroll owner, metadata wrapping, and touch targets. Cover direct-navigation/stale-permission errors and deletion reference presentation.
- Localize all new copy. Reuse the existing error surface for MCP/input unavailable; failed updates preserve prior accepted setup.
- Extend authenticated Shared-secret browser scenarios with MCP binding, repo-free interactive/automation use, policy revocation, usage display, and management denial. Reuse existing mock-agent and local receiver/fixture patterns rather than add test-only product behavior.
- Update `docs/public/team-access.md` and `docs/public/automation-and-mcp.md` following `/docs-maintainer`. Explain personal-reference failure and management authorization changes, current phases, and delivered-credential exposure.

## Out of scope

New settings navigation, assignment UI, new grants/profile credentials, generic review passes, real provider credentials, deployment, and shared-dev schedule or configuration changes.

## Acceptance

1. Manager can recognize/select Shared ownership and policy and save through existing controls on desktop/phone; non-managers read definitions and use independently authorized selectors. Missing references and permission failures remain visible and localized without overflow or lost keyboard access.
2. An isolated owner-to-collaborator repo-free task records real MCP use that the owner can inspect. As refined in the plan, complementary policy-aware resolver/loopback and unchanged materialization checks establish the synthetic input values in delivery formats, replacing the original single combined receiver history. Revocation blocks subsequent prompt/terminal use while normal task reads remain available. Automation preflight/delivery retains creator attribution.
3. Public docs and contracts describe compatibility and scope accurately. Stable integrated affected checks pass or have specific, evidenced remaining failures; no local check is presented as hosted/deployment evidence.

## ASCII UI preview

See [full previews UI-01, UI-02, and UI-03](plan.md#ascii-ui-preview), mapped to `005.9`, `001.1`, and `004.6`. The same labels and policy information appear on phone; phone stacks the existing row.

```text
UI-01 desktop
[Authorization] [portal-dev (Shared / Owner and collaborators) v]
                                               [Save changes]

UI-01 phone
Input name
[Authorization                         ]
Secret reference
[portal-dev                          v]
 Shared / Owner and collaborators
[Save changes                          ]

UI-02: Portal MCP [Read only]
UI-03: Portal MCP: Authorization is unavailable to this account.
       MCP changes were not applied.
```

Do not treat illustrative wording/spacing as new UI primitives. Preserve existing scrolling and save owners; all rendered copy uses repository locales.

## Verification

Run from repository root with workspace dependencies installed. The commands below are verification entry points; Results records the executed selections and outcomes. The focused MCP helper reuses the existing authenticated Shared-secret setup. Runtime histories and UI-only presentation checks are identified separately.

```bash
(cd apps/web && pnpm exec vitest run components/settings/workspaces/mcp-definition-form.test.tsx components/task/chat/mcp-explorer/mcp-selection-presentation.test.ts components/settings/secret-delete-error.test.ts)
(cd apps/web && pnpm run lint)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm run i18n:check)
(cd apps/web && pnpm run i18n:parity)
(cd apps/web && pnpm e2e:run --host --project auth -- tests/auth/shared-secrets.spec.ts tests/auth/mcp-shared-secrets.spec.ts)
(cd apps/web && pnpm e2e:run --host --project mobile-chrome -- tests/auth/mobile-shared-secrets.spec.ts tests/auth/mobile-mcp-shared-secrets.spec.ts)
(cd apps/backend && go test -trimpath -tags fts5 -race ./internal/agent/mcpconfig/... ./internal/agent/settings/handlers ./internal/secrets ./internal/task/service ./internal/agent/runtime/lifecycle ./internal/backendapp ./internal/automation ./internal/orchestrator -count=1)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.test.py
python3 scripts/lint-spec-files.py --all
node scripts/validate-public-docs.mjs
git diff --check
```

Run broad affected-package checks on stable integrated inputs once. Capture baseline comparison only for observed failures; do not mark pre-existing failures as a pass. Use `bash scripts/lint-go-changed <actual changed Go paths>` for affected Go lint; derive those paths from the final diff so new test files are included.

The existing Kind fixture is auth-disabled and uses an unauthenticated API client, so it does not represent Shared ownership or distinct callers. No new Kubernetes case was added. The plan records the existing delivery-format evidence and leaves a Kubernetes/provider pilot unverified.

## Files likely touched

- `apps/web/components/settings/workspaces/mcp-secret-select.tsx`, `mcp-config-fields.tsx`, `mcp-settings.tsx`, `mcp-definition-form.tsx`, marketplace controls
- `apps/web/components/settings/secret-delete-error.ts`, `secrets-delete-dialog.tsx`, existing secret reference types
- Existing MCP preparation/reconfiguration failure presentation and workspace decision consumers
- `apps/web/src/locales/*/*.json`
- `apps/web/e2e/tests/auth/shared-secrets-helpers.ts`, proposed `mcp-shared-secrets.spec.ts` and `mobile-mcp-shared-secrets.spec.ts`
- Public docs and the linked draft requirement/design extensions

## Dependencies

Task 03. Read web/scoped E2E instructions, `/mobile-parity`, existing MCP forms, the authenticated Shared-secret fixture, and the design's UI/compatibility sections. No extra implementation agent is authorized.

## Risks

A hidden button does not enforce management. Authenticated desktop tests use the `auth` project; phone auth tests use `mobile-chrome`. A passing picker does not prove delivery, and a successful process does not prove MCP connection or tool access. Agent/compute credentials are separate prerequisites, so fixtures must provide synthetic working configurations without making profile sharing part of this feature.

## Parallelism

`sequential`

## Results

The QA follow-up adds coverage for desktop alignment, long names at 320px, deferred application timing, and the message shown after a failed automation credential check. [QA follow-up verification](plan.md#qa-follow-up-verification)

The settings tests now select inputs within each accessible group. The desktop and phone cases passed and verified that arguments, literal values, and secret references persisted correctly. [CI fixup verification](plan.md#ci-fixup-verification)

PR remediation: reopen the existing Tools disclosure for a newly arriving MCP credential error even when another attention condition persists, while honoring later manual collapse and field edits. Keep the current desktop/phone composition. Extend the existing disclosure case and both shared browser journeys with denied-run hydration and causal save/usage/deletion response waits. Record the specification-linter test outcome explicitly. Focused rendered checks passed: 16 tests in the two affected frontend files, four desktop journeys (35.9s), and four phone journeys (36.9s). Full web lint and canonical typecheck passed. `python3 scripts/lint-spec-files.test.py` passed all 36 tests. Exact frontend commands are in the [PR remediation results](plan.md#pr-remediation-results); the managed desktop and phone commands below were rerun for the MCP-only specs with a fresh build followed by freshness-checked `--no-build`.

Implemented Shared ownership/policy labels, manager-only editing with retained selection access, missing-reference preservation/deletion labels, localized safe MCP/input failures, correct automation MCP source/recovery, and 44px phone/coarse-pointer options. The existing editor Save ownership stays intact. All supported locales have matching keys.

Original implementation rendered evidence: four new desktop cases passed (1.0m), and eight phone cases passed (1.6m: four new plus four existing Shared-secret cases). The original four desktop Shared-secret cases also passed before the final MCP-only presentation corrections. Final screenshots were visually checked against UI-01/02/03: stacked phone fields, complete ownership/policy text, visible Save, disabled read-only metadata, safe unavailable context, and unchanged accepted-setup explanation. Phone assertions measure the picker trigger and Shared option at least 44 CSS pixels high.

The native automation journey saves an enabled repo-free automation as collaborator, narrows policy, triggers a real admitted failed firing with no task/session/turn or added use, restores policy, then triggers a distinct successful firing with actual saved-creator/run/input use attribution. There is no separate manual retry API. Live-update UI-03 presentation uses intercepted session state; actual rejection and persisted safe context are covered by backend/lifecycle integration. Stale-403 UI handling and backend permission rejection are also separate checks, not one end-to-end authorization history.

Commands passed from repository root:

```bash
scripts/run-quiet e2e --summary -- env GOCACHE=/private/tmp/kandev-shared-mcp-go-cache TMPDIR=/private/tmp mise exec -- pnpm --dir apps/web e2e:run --host --project auth tests/auth/mcp-shared-secrets.spec.ts
scripts/run-quiet e2e --summary -- env GOCACHE=/private/tmp/kandev-shared-mcp-go-cache TMPDIR=/private/tmp mise exec -- pnpm --dir apps/web e2e:run --host --no-build --project mobile-chrome tests/auth/mobile-mcp-shared-secrets.spec.ts
```

Original implementation unit command from `apps/web` passed 78 tests in eight files:

```bash
mise exec -- pnpm exec vitest run components/settings/workspaces/mcp-definition-form.test.tsx components/settings/secret-delete-error.test.ts components/settings/secrets-delete-dialog.test.tsx components/task/chat/mcp-explorer/mcp-selection-presentation.test.ts components/automations/automation-credentials.test.tsx components/automations/automation-agent-tools-section.test.tsx components/automations/automation-editor-groups.test.tsx components/automations/automation-editor-save.test.ts
```

Full web lint and canonical `pnpm run typecheck` passed; affected checks passed after the source-label correction. Localization checks/parity passed, with zero missing/extra keys (753 pre-existing orphan-key advisories). Changed-file lint and the final frontend diff check passed. The later touch-target change is limited to existing CSS classes and browser assertions.

Public guides updated: `team-access.md` serves workspace administrators configuring access and Shared MCPs; `automation-and-mcp.md` serves automation authors/executor administrators configuring and diagnosing delivery. Public-doc validation passed for all 57 pages. Broader check failures/limits are recorded in the plan.

No Kubernetes-specific or live-provider connection/tool-invocation result is claimed; the plan records the bounded transport evidence. Screenshots are local verification artifacts and are excluded from the proposed diff. PR #5773 includes commit-pinned HTTPS screenshots under its Screenshots section.
