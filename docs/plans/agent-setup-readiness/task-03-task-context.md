---
id: "03-task-context"
title: "Add task and recovery entry points"
status: done
wave: 3
depends_on:
  - "02-install-and-sign-in"
plan: "plan.md"
requirements:
  - REQ-AGENTS-SETUP-READINESS-001
acceptance_criteria:
  - AC-AGENTS-SETUP-READINESS-001.2
  - AC-AGENTS-SETUP-READINESS-001.6
  - AC-AGENTS-SETUP-READINESS-001.7
  - AC-AGENTS-SETUP-READINESS-001.8
system_design:
  - ../../specs/agents/system-design/agent-setup-readiness.md
---

# Task 03. Add task and recovery entry points

## Summary

Use host setup in a task draft when the selected profile and executor match
its scope. Use the recorded executor in session recovery and keep the
existing explicit start and retry actions.

## In scope

- Determine whether the saved concrete profile, selected executor, and host
  setup share a credential context. Use existing settings and launch context
  evidence. Expose a safe hint to the form.
- Open the existing setup flow from Start Task and return to the same draft.
  Keep remote and unknown contexts on their appropriate credential guidance.
- Label recovery with the recorded executor. Update public setup guidance
  for the completed desktop and phone flow.

## Outside this work order

- New workflow admission, runtime recovery rules, or task launch retries.
- Auth checks from a remote executor or change to the desktop tour.

## Acceptance

- The user can finish setup for a matching host agent, return to the same
  title, prompt, profile, and executor, then start the task explicitly.
- Switching to SSH, a container, or another profile rejects the earlier
  host setup result for the new selection. Recovery shows the actual
  executor's action and keeps its existing retry and session identity.
- Desktop and phone show the same available action. Focus returns to the
  opener and the recovery action remains reachable by touch.

## ASCII UI preview

### UI-03. Start Task and session recovery

```text
Start Task
  [Agent      Claude Code]
  [Executor   Worktree]
  Sign-in needed on Kandev server
  [ Set up Claude Code    ]
  [ Start                 ]

SSH recovery
  Claude Code needs sign-in on build-ssh
  [Configure credentials]       [Retry]
```

Phone layout uses one column. See the [complete preview](plan.md#ui-03-start-task-and-session-recovery)
and [phone sign-in surface](plan.md#ui-02-phone-agent-setup).
This region implements AC-AGENTS-SETUP-READINESS-001.6–.8.

## Verification

```bash
(cd apps/web && pnpm exec vitest run components/task-create-dialog-composition.test.tsx components/task/chat/session-recovery-card-authentication.test.tsx)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm run i18n:check)
(cd apps/web && pnpm e2e:run --project agent-setup-readiness --no-build)
(cd apps/web && pnpm e2e:run --project mobile-agent-setup-readiness --no-build)
(cd apps/web && pnpm e2e:run --project chromium --no-build e2e/tests/session/session-authentication-recovery.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome --no-build e2e/tests/session/mobile-session-authentication-recovery.spec.ts)
node scripts/validate-public-docs.mjs
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

Extend existing recovery cases with an attributable executor. In the task
test, hold a host check in flight while the user changes executor. Assert
that exactly one task starts after the explicit submission. Inspect the
phone and desktop recovery captures.

## Files likely touched

- `apps/web/components/task-create-dialog.tsx`,
  `apps/web/components/task-create-dialog-computed.ts`, and
  `apps/web/components/task-create-dialog-form-body.tsx`.
- `apps/web/components/task/chat/session-recovery-card.tsx` and its
  authentication tests.
- `apps/web/lib/state/slices/settings/types.ts` and authorized execution
  settings projections if the selector needs a redacted scope hint.
- `apps/web/e2e/tests/task/{create-task-agent-setup,mobile-create-task-agent-setup}.spec.ts`
  and the existing session recovery specs.
- `docs/public/use-kandev.md` and `docs/public/agents-and-profiles.md`.

## Dependencies

[Task 02](task-02-install-and-sign-in.md) supplies the reusable setup flow.

## Risks

- The task profile and its workflow or executor may select different
  credentials. Attach the action only with matching evidence.
- A prepared session can carry a retained native conversation. Keep retry
  and eligibility with the current recovery control owner.

## Parallelism

Sequential.

## Inputs

- [Task context](../../specs/agents/system-design/agent-setup-readiness.md#task-context)
- [Existing recovery design](../../specs/agents/system-design/session-authentication-recovery.md)
- [Remote authentication admission](../../specs/agents/system-design/remote-auth-admission.md)

## Results

Implemented host-scoped task setup and retained-draft return paths. Recovery
uses the recorded executor snapshot when present and resolves its persisted
executor ID through the executor catalogue when the snapshot is absent. The
recovery card keeps its existing explicit retry and session identity.

Verification passed: 8 focused frontend test files (92 tests); desktop and
phone task setup E2E (one each, included in the setup project results); desktop
and phone authentication-recovery E2E (one each); typecheck, lint, i18n,
public-doc validation, specification validation, and specification lint.
