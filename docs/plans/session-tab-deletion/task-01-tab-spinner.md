---
id: "01-tab-spinner"
specification_version: 1
title: "Show progress in the close button"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-SESSION-SHUTDOWN-RECOVERY-001
acceptance_criteria:
  - AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.6
system_design:
  - ../../specs/tasks/system-design/session-shutdown-recovery.md
---

# Task 01: Show progress in the close button

## Summary

Drive tab progress from the shared deletion request. Preserve error recovery.

## In scope

Tab confirmation, shared feedback routing and focused regression tests.

## Out of scope

Changes to session eligibility, phone layout or backend behavior.

## Acceptance

- AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.6 Both tab paths keep stable, accessible progress without a loading toast.
- Confirmed failure restores the control and retains existing recovery options.

## ASCII UI preview

Desktop session strip (AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.6, Chromium held delete)

```text
Ready          [1 Ultra x] [2 Luna  ]
Pending        [1 Ultra o] [2 Luna  ]
Switched       [1 Ultra o] [2 Luna x]
Success                    [2 Luna  ]
Failed         [1 Ultra x] [2 Luna  ]   Toast [Retry]
```

The fixed tab strip sits above the scrolling conversation. The rotating ring (o) replaces the close icon in its existing slot. Only the target is disabled. Labels and spacing are illustrative. Retry appears only for recoverable errors. Phone session menus keep their existing feedback.

[Full preview](plan.md#ascii-ui-preview)

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task/session-tab.tsx",
    "apps/web/components/task/session-tab-close-action.tsx",
    "apps/web/components/task/use-session-tab-delete.ts",
    "apps/web/components/task/use-session-tab-delete.test.ts",
    "apps/web/hooks/domains/session/session-shutdown-controller.ts",
    "apps/web/hooks/domains/session/session-shutdown-feedback.ts",
    "apps/web/hooks/domains/session/session-shutdown-types.ts",
    "apps/web/hooks/domains/session/use-session-actions.recovery.test.ts",
    "apps/web/lib/session/session-shutdown-state.ts",
    "apps/web/e2e/tests/session/session-tab-management.spec.ts",
    "apps/web/e2e/tests/task/session-shutdown.spec.ts",
    "apps/web/e2e/tests/task/mobile-session-shutdown.spec.ts"
  ],
  "scenarios": [
    {
      "id": "pending",
      "ac": [
        "AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.6"
      ],
      "owner": "01-tab-spinner",
      "setup": "Two deletable tabs with delete-on-close enabled",
      "action": "Hold session.delete after confirming via X and separately via menu, then switch tabs",
      "expected": "One request, disabled busy status in same slot, stable widths and no progress toast. Release removes only the target after reload.",
      "check": "Playwright chromium",
      "surfaces": [
        "desktop"
      ]
    },
    {
      "id": "failure",
      "ac": [
        "AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.6"
      ],
      "owner": "01-tab-spinner",
      "setup": "Two eligible sessions",
      "action": "Fail deletion, retry a recoverable failure with a held response and separately deny deletion",
      "expected": "Session retained, close restored, one error. Retry shows spinner again. Denial offers no Retry.",
      "check": "Playwright chromium",
      "surfaces": [
        "desktop"
      ]
    },
    {
      "id": "phone",
      "ac": [
        "AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.6"
      ],
      "owner": "01-tab-spinner",
      "setup": "Phone with two sessions",
      "action": "Confirm deletion and hold response",
      "expected": "Existing progress remains visible and clears on success.",
      "check": "Playwright mobile-chrome",
      "surfaces": [
        "phone"
      ]
    }
  ]
}
```

## Verification

For AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.6, capture the held request before and after switching, compare button bounds and tab widths, inspect busy status and toast count, then verify membership after reload. Capture failure and retry states and unchanged phone feedback. Keep the Playwright reports and focused test output.

```bash
(cd apps/web && pnpm exec vitest run components/task/use-session-tab-delete.test.ts hooks/domains/session/use-session-actions.recovery.test.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/task/session-shutdown.spec.ts tests/session/session-tab-management.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/task/mobile-session-shutdown.spec.ts)
```

## Files likely touched

- `apps/web/components/task/session-tab.tsx`
- `apps/web/components/task/session-tab-close-action.tsx`
- `apps/web/components/task/use-session-tab-delete.ts`
- `apps/web/components/task/use-session-tab-delete.test.ts`
- `apps/web/hooks/domains/session/session-shutdown-controller.ts`
- `apps/web/hooks/domains/session/session-shutdown-feedback.ts`
- `apps/web/hooks/domains/session/session-shutdown-types.ts`
- `apps/web/hooks/domains/session/use-session-actions.recovery.test.ts`
- `apps/web/lib/session/session-shutdown-state.ts`
- `apps/web/e2e/tests/session/session-tab-management.spec.ts`
- `apps/web/e2e/tests/task/session-shutdown.spec.ts`
- `apps/web/e2e/tests/task/mobile-session-shutdown.spec.ts`

## Dependencies

None

## Risks

A blanket toast suppression could hide Retry or Refresh. Exercise failure after submitting the action.

## Parallelism

sequential

## Inputs

[Desktop tab deletion](../../specs/tasks/system-design/session-shutdown-recovery.md#desktop-tab-deletion-6) and the existing held WebSocket fixtures.

## Results

On a fresh checkout, install frontend dependencies with `(cd apps && pnpm install --frozen-lockfile)` before running verification.

The initial unit run exposed toast routing and missing tab error recovery. Resetting queued mock replies isolated the failure from later tests. The final unit run passed all 88 tests and verified feedback routing and retry state. The desktop run verified the visible close-button spinner and covered the menu, retry, denial and lost reply. The mobile run used Chromium phone emulation.

```json
[
  {
    "id": "pending",
    "attempt": 1,
    "revision": "479299fbc7 + working tree",
    "digest": "7c65e5915780a7344e4db8c1d8f0d1012bff7bd006f33da1360cb2ecc8c982b1",
    "observed": "Closing or using the menu shows a disabled spinner without a progress toast. Switching preserves it. Only the target disappears after reload.",
    "evidence": [
      "~/.cache/kdev-control/runs/tab-spinner-149ad017/desktop.log",
      "~/.cache/kdev-control/runs/tab-spinner-149ad017/unit.log",
      "~/.cache/kdev-control/runs/tab-spinner-149ad017/desktop-background-delete.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/tab-spinner-149ad017/desktop.log": "de9c1780ab0924756518b883febca3f925b400acc15596f0971a9a0e79bad095",
      "~/.cache/kdev-control/runs/tab-spinner-149ad017/unit.log": "20ca20d2f7177734a680a0d807dac4a0c4f96aa240dfc8772738d0259da82666",
      "~/.cache/kdev-control/runs/tab-spinner-149ad017/desktop-background-delete.png": "f02cfbba101c3faf64ca7b2215f6ca0e66c4f0b80a2632c4fbf265461e0ae15b",
      "~/.cache/kdev-control/runs/tab-spinner-149ad017/tab-delete-pending.png": "26252357ea6790f6cd70999cf630504b7cb6341e4fe6264691c00380273c71f4"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/tab-spinner-149ad017/tab-delete-pending.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same button shows progress without a second notification.",
        "visual_verdict": "pass",
        "visual": "The ring fits the close slot and the tab retains its width."
      }
    }
  },
  {
    "id": "failure",
    "attempt": 1,
    "revision": "479299fbc7 + working tree",
    "digest": "7c65e5915780a7344e4db8c1d8f0d1012bff7bd006f33da1360cb2ecc8c982b1",
    "observed": "Failure restores the button. Retry clears the error and displays the spinner until removal. Permission denial offers no retry.",
    "evidence": [
      "~/.cache/kdev-control/runs/tab-spinner-149ad017/desktop.log",
      "~/.cache/kdev-control/runs/tab-spinner-149ad017/unit.log",
      "~/.cache/kdev-control/runs/tab-spinner-149ad017/retry.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/tab-spinner-149ad017/desktop.log": "de9c1780ab0924756518b883febca3f925b400acc15596f0971a9a0e79bad095",
      "~/.cache/kdev-control/runs/tab-spinner-149ad017/unit.log": "20ca20d2f7177734a680a0d807dac4a0c4f96aa240dfc8772738d0259da82666",
      "~/.cache/kdev-control/runs/tab-spinner-149ad017/retry.log": "3d60a2c9a3192d5a78db5097dd5a2917a4590dfd0a898a8150fe28ae4c58006a",
      "~/.cache/kdev-control/runs/tab-spinner-149ad017/desktop-delete-failed.png": "8f1ec535019d7d16be803857a2fdef63b96a93d44740eb6f5d31277dabd707dc"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/tab-spinner-149ad017/desktop-delete-failed.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retry is available directly on the error.",
        "visual_verdict": "pass",
        "visual": "The close control returns and the error leaves the tab strip accessible."
      }
    }
  },
  {
    "id": "phone",
    "attempt": 1,
    "revision": "479299fbc7 + working tree",
    "digest": "7c65e5915780a7344e4db8c1d8f0d1012bff7bd006f33da1360cb2ecc8c982b1",
    "observed": "Mobile retained inline progress until deletion and selected the surviving session.",
    "evidence": [
      "~/.cache/kdev-control/runs/tab-spinner-149ad017/phone.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/tab-spinner-149ad017/phone.log": "7ff7d5be846b07d62cadfd4d7338ab4bed1751b6d4b61ce7abd05ea02b0382ec",
      "~/.cache/kdev-control/runs/tab-spinner-149ad017/phone-slow-delete-pending.png": "93801d0ff1ec84d7406896e019c77cb7840b742f3bcc736ee58867c62b960328"
    },
    "verdict": "pass",
    "review": {
      "phone": {
        "capture": "~/.cache/kdev-control/runs/tab-spinner-149ad017/phone-slow-delete-pending.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone uses its existing session feedback.",
        "visual_verdict": "pass",
        "visual": "The pending message remains readable in the phone layout."
      }
    }
  },
  {
    "id": "pending",
    "attempt": 2,
    "resolution": "Reran the focused journey after the Kubernetes CI correction changed the package.",
    "revision": "36ea6e3f76 + working tree",
    "digest": "df4bdbf3ebabffe0b6a4abd50c5c64277e89d626af3ca35ed373bd1895f12c5c",
    "observed": "Closing or using the menu shows a disabled spinner without a progress toast. Switching preserves it. Only the target disappears after reload.",
    "evidence": [
      "~/.cache/kdev-control/runs/tab-spinner-ci-149ad017/desktop.log",
      "~/.cache/kdev-control/runs/tab-spinner-ci-149ad017/unit.log",
      "~/.cache/kdev-control/runs/tab-spinner-ci-149ad017/desktop-background-delete.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/tab-spinner-ci-149ad017/desktop.log": "15d05f0f4591e61b5ce222bf5bb55a3f0fda400a0fb6d9501cb17a7e7d579d11",
      "~/.cache/kdev-control/runs/tab-spinner-ci-149ad017/unit.log": "6d68d58e93bc4d699c61a7eef8bebb7efab9e245d9a5574a0bdb8ffa2f7508e5",
      "~/.cache/kdev-control/runs/tab-spinner-ci-149ad017/desktop-background-delete.png": "1b0d5a3fc6d2c89ef497a444ea6f994af7bcf0b046a123e719427a4e32550193",
      "~/.cache/kdev-control/runs/tab-spinner-ci-149ad017/tab-delete-pending.png": "17ba97fc5be9d10fa14989fa29295d739d8f4069d500713c6d748323ba60a992"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/tab-spinner-ci-149ad017/tab-delete-pending.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same button shows progress without a second notification.",
        "visual_verdict": "pass",
        "visual": "The ring fits the close slot and the tab retains its width."
      }
    }
  },
  {
    "id": "failure",
    "attempt": 2,
    "resolution": "Reran the focused journey after the Kubernetes CI correction changed the package.",
    "revision": "36ea6e3f76 + working tree",
    "digest": "df4bdbf3ebabffe0b6a4abd50c5c64277e89d626af3ca35ed373bd1895f12c5c",
    "observed": "Failure restores the button. Retry clears the error and displays the spinner until removal. Permission denial offers no retry.",
    "evidence": [
      "~/.cache/kdev-control/runs/tab-spinner-ci-149ad017/desktop.log",
      "~/.cache/kdev-control/runs/tab-spinner-ci-149ad017/unit.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/tab-spinner-ci-149ad017/desktop.log": "15d05f0f4591e61b5ce222bf5bb55a3f0fda400a0fb6d9501cb17a7e7d579d11",
      "~/.cache/kdev-control/runs/tab-spinner-ci-149ad017/unit.log": "6d68d58e93bc4d699c61a7eef8bebb7efab9e245d9a5574a0bdb8ffa2f7508e5",
      "~/.cache/kdev-control/runs/tab-spinner-ci-149ad017/desktop-delete-failed.png": "508c8e46078a76c5d59916efa1efd4acbc90c0a8410d837f169d94766c458b67"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/tab-spinner-ci-149ad017/desktop-delete-failed.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retry is available directly on the error.",
        "visual_verdict": "pass",
        "visual": "The close control returns and the error leaves the tab strip accessible."
      }
    }
  },
  {
    "id": "phone",
    "attempt": 2,
    "resolution": "Reran the focused journey after the Kubernetes CI correction changed the package.",
    "revision": "36ea6e3f76 + working tree",
    "digest": "df4bdbf3ebabffe0b6a4abd50c5c64277e89d626af3ca35ed373bd1895f12c5c",
    "observed": "Mobile retained inline progress until deletion and selected the surviving session.",
    "evidence": [
      "~/.cache/kdev-control/runs/tab-spinner-ci-149ad017/phone.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/tab-spinner-ci-149ad017/phone.log": "92256e0fb5966c0db606f8d1aef57ec294eb41b1bf6678a19f041cbaf1d0cc49",
      "~/.cache/kdev-control/runs/tab-spinner-ci-149ad017/phone-slow-delete-pending.png": "ef7f6fe3438a7d16c1696ade4104fa575ec4380e17a45908e047a13884f5d729"
    },
    "verdict": "pass",
    "review": {
      "phone": {
        "capture": "~/.cache/kdev-control/runs/tab-spinner-ci-149ad017/phone-slow-delete-pending.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone uses its existing session feedback.",
        "visual_verdict": "pass",
        "visual": "The pending message remains readable in the phone layout."
      }
    }
  }
]
```
