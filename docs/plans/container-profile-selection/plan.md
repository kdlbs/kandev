---
created: 2026-12-27
status: implemented
legacy_specs: []
requirements:
  - REQ-AGENTS-REMOTE-AUTH-ADMISSION-002
system_design:
  - ../../specs/agents/system-design/remote-auth-admission.md
---

# Implementation Plan: Select compatible container agent profiles

## Overview

[Issue #6299](https://github.com/kdlbs/kandev/issues/6299) at `27b524f6603d`. With Local Docker and no executor methods, the current helper returned `no-spec` for dynamic and `no-creds` for a configured Codex profile. It looks up the synthetic family and ignores profile environment entries. Boot hydration currently restores creation time only.

## Scope

Deliver [AGENTS-REMOTE-AUTH-ADMISSION-002](../../specs/agents/requirements/remote-auth-admission.md) (AC-AGENTS-REMOTE-AUTH-ADMISSION-002.1, AC-AGENTS-REMOTE-AUTH-ADMISSION-002.2, AC-AGENTS-REMOTE-AUTH-ADMISSION-002.3) in one independent order. Prove the failure locally before the Docker journey.

### Out of scope

No new credential transport, provider authentication, routing policy, layout or copy. No new executor types or real-provider parity claims.

## Technical approach

Agents owns method declarations. Extend AgentProfileOption with minimal binding metadata and enabled route IDs. Share projection between toAgentProfileOption and hydrateSelectorProfileOptions, preserving revision and sort rules. Pass the scoped inventory through every isAgentConfiguredOnExecutor caller, including Quick Chat defaults, disabled reasons and submit checks. Resolve dynamic IDs before family lookup. Check all enabled targets separately, rejecting empty sets, invalid targets and conflicting bindings before any positive route. Preserve loading and feature gates.

| Family and executor | Evidence | Expected |
| --- | --- | --- |
| Claude OAuth or Codex key on managed Docker | Catalog env key, unit and mock Codex browser | Profile alone qualifies, unrelated key fails |
| Dynamic on remote | Mixed candidate unit and Docker fallback | All enabled concrete targets qualify independently |
| Local, file, methods-less or plugin-owned | Existing compatibility controls | Preserve existing routes and reject malformed managed selections |

## ASCII UI preview

UI-01 covers AC-AGENTS-REMOTE-AUTH-ADMISSION-002.1 through .3. Create task, expanded agent list on desktop and phone.

```text
Before                    Eligible / restored       Conflict (all blocked)
Local Docker              Local Docker              Local Docker
  No compatible profiles    First                     No compatible profiles
                            Second
                            Two accounts
                          [Create task]
```

Only membership changes. Labels and order illustrate seed data. Keep existing list scrolling, phone sheet and primary action. Session selection also filters. Handoff and Quick Chat keep their existing disabled states. Verify UI-01 in the Docker scenario.

## Tests

AC-AGENTS-REMOTE-AUTH-ADMISSION-002.1, AC-AGENTS-REMOTE-AUTH-ADMISSION-002.2, AC-AGENTS-REMOTE-AUTH-ADMISSION-002.3 share the focused regression in [the work order](task-01-container-profile-selection.md#verification).

The predicate accepts matching keys, rejects conflicts even alongside a file, and excludes missing, nested, disabled and empty targets. Disabled routes do not veto a valid sibling. Run `(cd apps/web && pnpm exec vitest run lib/agent-executor-compat.test.ts lib/settings/agent-profile-selector-order.test.ts)`.

## E2E tests

The containers project verifies AC-AGENTS-REMOTE-AUTH-ADMISSION-002.1, AC-AGENTS-REMOTE-AUTH-ADMISSION-002.2, AC-AGENTS-REMOTE-AUTH-ADMISSION-002.3 with `(cd apps/web && KANDEV_E2E_CONTAINERS=1 pnpm e2e:raw --project=containers tests/docker/dynamic-profile-accounts.spec.ts)`.
Both concrete choices and Two accounts return after correction. The successor answers once in the same container with its own account and intact sentinel.

## Work orders

- [x] [Task 01: Select compatible container agent profiles](task-01-container-profile-selection.md)

## Verification results

The configured profile and boot projection regressions failed before the fix. All 141 focused tests, web build, typecheck, formatting and lint passed. After building missing fixtures and an interrupted run, the Docker journey passed with form fields filled before selection and an explicit enabled-button check. Chromium showed both mock accounts and the dynamic choice on desktop and at phone width, with only the first fixture account retained during conflict. Fallback preserved the workspace and returned one answer. No physical phone or live provider was used.

PR review found an outdated enabled flag during boot hydration. The option now advances the enabled flag, kind and credential evidence with the profile revision. The focused web tests and typecheck passed. A repeat Docker browser run used a correlated message acknowledgement and produced identical desktop and phone eligibility captures.

## Risks

A file match could hide a conflict or stale boot data could re-enable an invalid candidate. Test both before launch.
