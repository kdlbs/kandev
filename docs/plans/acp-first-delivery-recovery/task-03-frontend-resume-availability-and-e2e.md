---
id: "03-frontend-resume-availability-and-e2e"
title: "Frontend Resume availability on delivery blocks and desktop/phone E2E"
status: in_progress
wave: 3
depends_on:
  - "02-explicit-resume-acp-settlement"
plan: "plan.md"
requirements:
  - REQ-PLATFORM-DURABLE-RESTART-RECONCILIATION-003
acceptance_criteria:
  - AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-003.2
  - AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-003.3
system_design:
  - ../../specs/platform/system-design/acp-first-delivery-recovery.md
  - ../../specs/platform/system-design/durable-agent-record-recovery.md
---

# Task 03: Frontend Resume availability on delivery blocks and desktop/phone E2E

## Summary

Keep **Resume** available in the desktop and phone recovery surface for
non-reconnecting `agent_delivery` blocks (including `uncertain`,
`unknown_prompt_outcome`, `unresolved_durable_work`, and
`recovery_identity_incomplete`), while preserving **Retry connection**,
**Stop**, and the `Continue from saved history` fallback when native ACP
`session/load` itself fails. Verify automatic and explicit ACP-first recovery
end to end on desktop and phone.

## In scope

- **Frontend delivery-recovery view model
  (`apps/web/hooks/domains/session/session-delivery-recovery-view.ts`):**
  - Update `canResumeDeliveryBlock(recovery, block)`:
    - Return `false` when `recovery?.phase === "reconnecting"` or
      `block?.consumer_reference !== "agent_delivery"`.
    - Return `true` for open `agent_delivery` blocks (including
      `phase === "uncertain"`, bound `unresolved_durable_work`,
      `unknown_prompt_outcome`, and `recovery_identity_incomplete`).
  - Keep `persistedDeliveryRecoveryNotice` clear and localized (reusing
    existing locale keys; if any new copy is needed, update all 7 locales +
    pseudo without Unicode em dashes).
- **Banner / recovery actions check
  (`apps/web/components/task/chat/session-stopped-banner.tsx`,
  `apps/web/components/task/recovery-actions.tsx`):**
  - Confirm `SessionStoppedBanner` renders **Resume** cleanly on
    non-reconnecting `agent_delivery` blocks, keeps **Retry connection** and
    **Stop** where appropriate, and surfaces **Continue from saved history**
    only when explicit `Resume` returns a typed `session_restore_required`
    conflict (native ACP `session/load` failure).
  - Preserve mobile parity:
    - Desktop: inline wrapping action row inside the composer recovery region.
    - Phone: full-width stacked action buttons with `>= 44px` height, safe-area
      clearance, single chat scroll owner, and keyboard usability.
- **Unit tests:**
  - Update `apps/web/hooks/domains/session/session-delivery-recovery-view.test.ts`
    (reflecting `canResumeDeliveryBlock` returning `true` for `uncertain` and
    bound `unresolved_durable_work` blocks, and `false` while `reconnecting` or
    for non-delivery blocks).
  - Verify/extend `apps/web/components/task/chat/session-stopped-banner-legacy.test.tsx`
    and `session-stopped-banner-continuation.test.tsx`.
- **Real-backend Playwright E2E (desktop + phone):**
  - Update `apps/web/e2e/helpers/delivery-record-recovery.ts`,
    `apps/web/e2e/tests/session/durable-record-recovery.spec.ts`, and
    `apps/web/e2e/tests/session/mobile-durable-record-recovery.spec.ts`:
    - Cover automatic ACP-first recovery and explicit **Resume** when
      `processIdentityKnown === false` / uncertain delivery block is present
      and no live owner is running.
    - Assert the real ACP session resumes, the normal composer returns, one
      informational interruption message is shown (retained across reload),
      zero interrupted prompts are resent, and a distinct new prompt submits
      normally.
    - Assert phone layout: stacked full-width recovery buttons with `>= 44px`
      touch targets, no horizontal overflow, and single scroll owner.

## UI presentation target (desktop and phone)

```text
Desktop (>= 768px):
+------------------------------------------------------------------------+
| [!] Previous prompt outcome is unknown after interruption              |
|  [ Resume ]   [ Retry connection ]   [ Stop ]                          |
+------------------------------------------------------------------------+

Phone (390px):
+------------------------------------+
| [!] Previous prompt outcome is     |
|     unknown after interruption     |
| [            Resume              ] |  (>= 44px)
| [       Retry connection         ] |  (>= 44px)
| [             Stop               ] |  (>= 44px)
+------------------------------------+
```

## Out of scope

- Backend settlement or process-liveness logic (Tasks 01 and 02).
- New overlays, drawers, modals, or navigation destinations.

## Acceptance

- `canResumeDeliveryBlock` returns `true` for open `agent_delivery` blocks when
  not `reconnecting`, and `false` when `reconnecting` or for non-delivery
  blocks.
- Desktop and phone render **Resume** on non-reconnecting `agent_delivery`
  blocks (with `>= 44px` full-width stacked phone targets and single scroll
  owner), and transition cleanly to the normal composer + one informational
  interruption notice after automatic recovery or explicit **Resume**.
- `Continue from saved history` appears only after a typed native
  `session/load` failure (`session_restore_required`).
- All unit tests and desktop + phone E2E suites pass against the real backend.

## Verification

```bash
(cd apps/web && pnpm test -- hooks/domains/session/session-delivery-recovery-view.test.ts components/task/chat/session-stopped-banner-legacy.test.tsx components/task/chat/session-stopped-banner-continuation.test.tsx)
(cd apps/web && pnpm e2e:run --project chromium tests/session/durable-record-recovery.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/session/mobile-durable-record-recovery.spec.ts)
```

## Results

- `apps/web` unit tests for the recovery view and stopped-session banner pass.
- `apps/web` typecheck and changed-file oxlint pass.
- The desktop and phone Playwright suites are still required against the real backend before this work order closes.
