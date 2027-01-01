# Remote metrics review corrections

These corrections respond to the reviewer findings for work-tree identity
`48226dfe9e9d707f7d13f088b72cda1673a9258faeda3c14f396851bb27134bb` over
base `ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66`.

## Corrections

- Use one live freshness clock for global and scoped metrics. Each new
  observation resets the clock immediately, and all relevant sample and scoped
  source timestamps schedule their expiry.
- Reject scoped machine facts when their own source timestamp is stale, or when
  current status is disconnected, collection is disabled, or metrics are
  unavailable.
- Format capacities with localized numbers and standard IEC symbols (`GiB`,
  `PiB`, and related units). This avoids unsupported `Intl` unit names and
  keeps large values readable at 320px.
- Add standard side and safe-area bottom insets to the phone recovery estimate
  drawer body.
- The preceding Linux collector correction reads `/proc/self/status` and keeps
  processor identity from a bounded prefix of oversized `/proc/cpuinfo`.
  Its tests and live Sprite probe are recorded in
  `../review-correction-linux-machine-facts-2026-12-18/README.md`.

## Verification

The web build and targeted checks passed:

- `pnpm run build:e2e`
- `pnpm run typecheck`
- `pnpm exec vitest run components/system-metrics/status-surface-metrics.test.tsx components/executor-recovery-estimate.test.tsx lib/remote-session-metrics.test.ts lib/format-binary-bytes.test.ts` — 4 files, 27 tests passed.
- Targeted Oxlint for the changed production files — passed.
- Targeted Oxlint E2E sleep rules for the three changed browser specs — passed.
- Targeted Prettier check — passed.
- `pnpm run i18n:check` — passed; it reported the existing 873 unreferenced catalog entries.

Browser flows used `e2e/playwright.task-experience.local.config.ts` to avoid
the managed runner's additional send-now fixture compilation on this 8 GiB
Sprite:

- `pnpm exec playwright test --config e2e/playwright.task-experience.local.config.ts --project=mobile-chrome --workers=1 tests/task/mobile-remote-01-estimates.spec.ts tests/task/mobile-remote-03-metrics.spec.ts` — 2 passed (2.3m).
- `pnpm exec playwright test --config e2e/playwright.task-experience.local.config.ts --project=chromium --workers=1 tests/task/remote-03-metrics.spec.ts` — 1 passed (1.9m).
- The final E2E bundle was rebuilt after the scoped timestamp regression case; both browser commands above use that bundle.

The browser specs verify three consecutive fresh values (31%, 32%, 33%) for
the same execution while the panel stays open, then actual expiry, placeholder
state, fresh recovery, CPU zero, and machine-facts clearing during disconnect,
disabled collection, and metric error despite a still-fresh HTTP snapshot. The
phone checks include 320px with `9 PiB / 16 PiB`, no horizontal overflow, and
the recovery estimate drawer insets at standard and 320px widths.

`desktop-metrics-event-evidence.json` and `phone-metrics-event-evidence.json`
retain sanitized timestamps and visible DOM states. They replace task, session,
and execution UUIDs with fixture aliases. Screenshots and event files are
stored here because Playwright's `test-results` directory is ignored and is
cleared by later runs. Raw traces remain private.

The focused Go collector regression and live probe are in the linked Linux
evidence directory. The full orchestrator/send-now fixture compilation remains
unrun as instructed; this record does not claim a full backend or managed E2E
suite pass. The successful browser fixture uses controlled local transport and
does not provision a cloud executor. Session Cost remains deferred.

## Screenshot index

- Desktop: selected metrics, expiry, zero recovery, waiting, disabled
  collection, partial and legacy facts, narrow panel, and 200% zoom captures.
- Phone: selected metrics, status drawer, machine facts, expiry, reconnect,
  disabled collection, and the 320px large-capacity layout.
- Recovery estimate: standard phone drawer and 320px drawer.

See `failed-attempts.md` for checks that initially failed and were corrected.
The full pre-correction Task 03 result records, including their original
digests, review notes, and proof hashes, are preserved in
`task-03-results-before-review-corrections.json`.
