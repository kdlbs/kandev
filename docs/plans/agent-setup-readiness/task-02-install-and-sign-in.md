---
id: "02-install-and-sign-in"
title: "Connect install and sign-in"
status: done
wave: 2
depends_on:
  - "01-host-readiness"
plan: "plan.md"
requirements:
  - REQ-AGENTS-SETUP-READINESS-001
acceptance_criteria:
  - AC-AGENTS-SETUP-READINESS-001.1
  - AC-AGENTS-SETUP-READINESS-001.2
  - AC-AGENTS-SETUP-READINESS-001.3
  - AC-AGENTS-SETUP-READINESS-001.4
  - AC-AGENTS-SETUP-READINESS-001.5
  - AC-AGENTS-SETUP-READINESS-001.6
system_design:
  - ../../specs/agents/system-design/agent-setup-readiness.md
---

# Task 02. Connect install and sign-in

## Summary

Carry the same agent row from install through sign-in and readiness on the
tour and Settings surfaces. Use the existing host login terminal and
explicit completion check.

## In scope

- Share the existing install job subscription, enqueue action, and status
  presentation across the tour and Settings. Keep the initiating row and
  its action mounted while the operation completes.
- Use the provider's existing login terminal and a fresh capability check.
  Localize status, guidance, and buttons.
- Integrate the phone Settings entry with the focused sign-in surface.
  Preserve the tour's model edits, footer, and desktop availability.

## Outside this work order

- Task draft and session recovery integration.
- Remote installer, account picker, or new provider credentials.

## Acceptance

- A user can select a supported agent on an empty host, install it, and
  open sign-in from the same row. A failed job and an inconclusive probe
  both leave an explicit retry.
- **Check sign-in** refreshes the active target before the row shows Ready.
  Cancel, permission limits, and superseded results preserve the correct
  status and action.
- The phone path reaches the same result with a visible action, readable
  terminal, and focus return. The desktop tour still uses its existing draft
  and save rules.

## ASCII UI preview

### UI-01. Desktop agent setup

```text
AI Agents                               On Kandev server
Claude Code    Sign-in needed                   [Sign in]
Codex          CLI needed                       [Install]

[Skip]                                             [Next]
```

### UI-02. Phone agent setup

```text
Sign in to Codex
On Kandev server
----------------------------
Provider login terminal
----------------------------
[ Check sign-in            ]
[ Cancel                   ]
```

See the states and geometry in the [full preview](plan.md#ascii-ui-preview).
These regions implement AC-AGENTS-SETUP-READINESS-001.1–.6.

## Verification

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/settings/agent-login-dialog.test.tsx components/settings/installed-agent-card.test.tsx hooks/domains/settings/use-agent-setup.test.tsx)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm run i18n:check)
(cd apps/web && pnpm e2e:run --project agent-setup-readiness --no-build)
(cd apps/web && pnpm e2e:run --project chromium --no-build e2e/tests/settings/onboarding-agent-setup.spec.ts e2e/tests/settings/agent-install-streaming.spec.ts e2e/tests/settings/agent-login-pty.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-agent-setup-readiness --no-build)
(cd apps/web && pnpm e2e:run --project mobile-chrome --no-build e2e/tests/office/mobile-onboarding-dialog.spec.ts)
git diff --check
```

Use a disposable CLI fixture and the regular install and terminal transports.
Reuse the deterministic install and PTY test patterns. Inspect desktop and
phone captures. Measure the phone action hitboxes, single scroll owner,
focus return, and document overflow.

## Files likely touched

- `apps/web/components/onboarding/{step-agents,agent-setup-fields}.tsx`
  and `apps/web/components/onboarding-dialog.tsx`.
- `apps/web/components/settings/{installed-agent-card,agent-login-dialog,pty-terminal-dialog}.tsx`
  and `apps/web/components/settings/agents/agent-install-catalog.tsx`.
- `apps/web/hooks/domains/settings/use-agent-setup.ts` and its test.
- `apps/web/lib/api/domains/settings-api.ts` and
  `apps/web/lib/types/http-agents.ts`.
- `apps/web/src/locales/*/agents.json` and the planned Settings E2E specs.

## Dependencies

[Task 01](task-01-host-readiness.md) supplies the host result and fresh check.

## Risks

- A successful install can move an agent between the catalog and installed
  list. Keep the completion action with the original row.
- The terminal can stay open after login. The explicit recheck owns
  readiness and must distinguish cancel from completion.

## Parallelism

Sequential.

## Inputs

- [Install and sign-in](../../specs/agents/system-design/agent-setup-readiness.md#install-and-sign-in)
- [Desktop and phone](../../specs/agents/system-design/agent-setup-readiness.md#desktop-and-phone)
- [First-run profile setup](../../specs/agents/requirements/first-run-agent-setup.md)

## Results

Implemented the shared install-to-sign-in row, host sign-in check, and
focused phone terminal flow. The desktop tour retains its draft and save
behavior, and the task form can reopen setup without losing its draft.

Verification passed: frontend production-style E2E build, typecheck, lint,
i18n check; desktop setup/task E2E (2 tests), phone setup/task E2E (2 tests),
existing desktop onboarding/install/PTY E2E (14 tests), and phone onboarding
E2E (1 test). Related focused component and hook tests are recorded in the
plan verification summary.
