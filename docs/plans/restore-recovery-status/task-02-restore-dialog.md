---
id: "02-restore-dialog"
title: "Restore dialog and documentation"
status: done
wave: 2
depends_on: ["01-restore-recovery-proof"]
plan: "plan.md"
requirements:
  - REQ-SYSTEM-PAGE-SYSTEM-PAGE-001
acceptance_criteria:
  - AC-SYSTEM-PAGE-SYSTEM-PAGE-001.10
  - AC-SYSTEM-PAGE-SYSTEM-PAGE-001.11
system_design:
  - ../../specs/system-page/system-design/system-page-01.md
---

# Task 02. Restore dialog and documentation

Cover `AC-SYSTEM-PAGE-SYSTEM-PAGE-001.10` and
`AC-SYSTEM-PAGE-SYSTEM-PAGE-001.11`. Follow the system design linked in the plan.

- Update `apps/web/lib/api/domains/system-api.ts` and the existing
  `apps/web/components/settings/system/restore-dialog.tsx`. Keep the recovery
  proof in the active dialog. Leave other System job consumers on the
  shared hook. Preserve the documented manual fallback.
- Add `apps/web/e2e/tests/system/{,mobile-}restore-reconnect.spec.ts`. Exercise the
  desktop and phone restore dialog with the WebSocket event withheld. The
  fallback must show success from the recovery route and request restart.
  Assert that a 503 alone does not display success. Use a disposable fixture.
- Update the existing restore procedure in `docs/public/operations.md` once
  the new flow passes.

Desktop and phone keep the existing transition from Restoring to Restore
complete, with the existing restart or manual relaunch action below the result.

```bash
cd apps
pnpm --filter @kandev/web test -- lib/api/domains/system-api.test.ts
cd web
pnpm e2e:run --host --project chromium -- tests/system/restore-reconnect.spec.ts
pnpm e2e:run --host --project mobile-chrome -- tests/system/mobile-restore-reconnect.spec.ts
```

Review verification covers a lost reply after restart submission. The client
checks for a new boot before reporting failure. It reports an unconfirmed
restart after three minutes if it cannot observe a new boot.
