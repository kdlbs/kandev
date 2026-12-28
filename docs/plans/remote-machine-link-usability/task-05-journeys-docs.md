---
id: "05-journeys-docs"
specification_version: 1
title: "End-to-end proof and public docs"
status: done
wave: 4
depends_on: ["01-word-secret", "02-link-endings", "03-download-feedback", "04-dashboard"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-MACHINE-ENROLL-001
  - REQ-EXECUTORS-MACHINE-ENROLL-002
  - REQ-EXECUTORS-MACHINE-ENROLL-007
acceptance_criteria:
  - AC-EXECUTORS-MACHINE-ENROLL-001.2
  - AC-EXECUTORS-MACHINE-ENROLL-001.7
  - AC-EXECUTORS-MACHINE-ENROLL-001.8
  - AC-EXECUTORS-MACHINE-ENROLL-001.9
  - AC-EXECUTORS-MACHINE-ENROLL-002.6
  - AC-EXECUTORS-MACHINE-ENROLL-007.2
system_design:
  - ../../specs/executors/system-design/remote-machine-enrollment.md
---

# Task 05: End-to-end proof and public docs

## Summary

Prove the four changes with the real helper on desktop, phone, and in a clean
Linux container, and update the public guide.

## In scope

- The existing enrollment, phone, and container specs, extended.
- The shared E2E helper: word secrets, chosen endings, and rows found by link ID.
- `docs/public/remote-machines.md`.
- Promotion of the requirement to `active` and the design to `current`.

## Out of scope

- New spec files, and tests on macOS (manual, in the user's test round).

## Acceptance

- All three journeys pass on a fresh production build.
- The guide covers the ending, showing the secret again, and the guessable-ending
  trade-off.

## ASCII UI preview

From [plan.md](plan.md#ascii-ui-preview).

No new composition. The journeys check `UI-01` to `UI-04`:

`UI-04: Active link on a phone` (Pixel 5 width, secret shown):

```text
+-----------------------------------+
| Lab boxes                 active  |
| Workspace: Core  Expires 15:42    |
| curl -fsS https://kandev  [Copy]  |
|   .example/m/lab-boxes | sh       |
| > Download the helper instead     |
| Shared secret                     |
| maple-river-candle-fox    [Copy]  |
| 3 machines                        |
| [        Hide secret        ]     |
| [        Close link         ]     |
+-----------------------------------+
```

## Scenarios

```json
{
 "version": 1,
 "inputs": [
  "docs/decisions/2026-12-14-outbound-machine-enrollment-identity.md",
  "apps/web/e2e/tests/remote-machines/enrollment.spec.ts",
  "apps/web/e2e/tests/remote-machines/mobile-enrollment.spec.ts",
  "apps/web/e2e/tests/remote-machines/containers/bootstrap.spec.ts",
  "apps/web/e2e/helpers/remote-machine-helper.ts",
  "docs/public/remote-machines.md",
  "apps/web/components/settings/remote-machines/new-link-dialog.tsx",
  "apps/web/components/settings/remote-machines/link-list.tsx",
  "apps/web/components/settings/remote-machines/link-secret.tsx",
  "apps/backend/internal/remotemachines/store.go",
  "apps/backend/internal/remotemachines/service.go",
  "apps/backend/internal/remotemachines/claim.go",
  "apps/backend/internal/remotemachines/handlers.go",
  "apps/backend/internal/remotemachines/pairing_handlers.go",
  "apps/backend/internal/remotemachines/codes.go",
  "apps/backend/internal/remotemachines/bootstrap.sh.tmpl",
  "apps/backend/internal/remotemachines/codes_test.go",
  "apps/backend/internal/remotemachines/words.txt",
  "apps/backend/internal/remotemachines/models.go",
  "apps/backend/internal/remotemachines/service_test.go",
  "apps/backend/internal/remotemachines/claim_test.go",
  "apps/backend/internal/remotemachines/secret_test.go",
  "apps/backend/internal/remotemachines/endings_test.go",
  "apps/backend/cmd/agentctl/connect_test.go",
  "apps/backend/internal/remotemachines/handlers_test.go",
  "apps/backend/internal/remotemachines/race_test.go",
  "apps/backend/internal/backendapp/storage.go",
  "apps/backend/internal/backendapp/remote_machines_test.go",
  "apps/backend/internal/persistence/storeconformance/remote_machines.go",
  "apps/backend/internal/remotemachines/pairing_handlers_test.go",
  "apps/backend/internal/remotemachines/wire/claim.go",
  "apps/backend/internal/remotemachines/bootstrap.go",
  "apps/backend/internal/remotemachines/bootstrap_test.go",
  "apps/web/components/settings/remote-machines/remote-machines.test.tsx",
  "apps/web/lib/remote-machines/presentation.ts",
  "apps/web/lib/remote-machines/presentation.test.ts",
  "apps/web/lib/api/domains/remote-machines-api.ts",
  "apps/web/lib/types/http-remote-machines.ts",
  "apps/web/src/locales/en/executors.json",
  "apps/web/src/locales/fr/executors.json",
  "apps/web/src/locales/ja/executors.json",
  "apps/web/src/locales/ko/executors.json",
  "apps/web/src/locales/pt-pt/executors.json",
  "apps/web/src/locales/zh-cn/executors.json",
  "apps/web/src/locales/zh-hk/executors.json",
  "apps/web/src/locales/zh-tw/executors.json",
  "apps/web/src/locales/pseudo/executors.json"
 ],
 "scenarios": [
  {
   "id": "journey-desktop",
   "ac": [
    "AC-EXECUTORS-MACHINE-ENROLL-001.2",
    "AC-EXECUTORS-MACHINE-ENROLL-001.7",
    "AC-EXECUTORS-MACHINE-ENROLL-001.8",
    "AC-EXECUTORS-MACHINE-ENROLL-001.9"
   ],
   "owner": "05-journeys-docs",
   "setup": "a fresh instance with the flag on",
   "action": "create a link ending in lab-boxes, reload, show the secret, enroll with the shown words, try the ending again, close the link, and create it again",
   "expected": "the shown secret enrolls a machine; the duplicate is refused with its values kept; after closing, the ending works again and the old secret is rejected",
   "check": "pnpm e2e:run enrollment.spec.ts",
   "surfaces": [
    "desktop"
   ],
   "cadence": "integrated"
  },
  {
   "id": "journey-phone",
   "ac": [
    "AC-EXECUTORS-MACHINE-ENROLL-001.2",
    "AC-EXECUTORS-MACHINE-ENROLL-001.8",
    "AC-EXECUTORS-MACHINE-ENROLL-007.2"
   ],
   "owner": "05-journeys-docs",
   "setup": "Pixel 5 viewport",
   "action": "create a link with an ending, then tap Show secret and Copy",
   "expected": "controls are at least 44 px high and full width, the secret is readable, and the page does not scroll sideways",
   "check": "pnpm e2e:run --project mobile-chrome mobile-enrollment.spec.ts",
   "surfaces": [
    "phone"
   ],
   "cadence": "integrated"
  },
  {
   "id": "journey-container",
   "ac": [
    "AC-EXECUTORS-MACHINE-ENROLL-001.7",
    "AC-EXECUTORS-MACHINE-ENROLL-002.6"
   ],
   "owner": "05-journeys-docs",
   "setup": "a clean Linux container with a terminal",
   "action": "run the real curl command",
   "expected": "the download message appears, the word secret enrolls the machine, and no file is left",
   "check": "pnpm e2e:run --project containers bootstrap.spec.ts",
   "surfaces": [],
   "cadence": "integrated"
  }
 ]
}
```

## Verification

```bash
(cd apps/web && pnpm e2e:run tests/remote-machines/enrollment.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/remote-machines/mobile-enrollment.spec.ts)
(cd apps/web && pnpm e2e:run --project containers tests/remote-machines/containers/bootstrap.spec.ts)
node --test scripts/validate-public-docs.test.mjs && node scripts/validate-public-docs.mjs
python3 scripts/list-docs.py validate && python3 scripts/lint-spec-files.py --all
```

## Files likely touched

- `apps/web/e2e/tests/remote-machines/enrollment.spec.ts`
- `apps/web/e2e/tests/remote-machines/mobile-enrollment.spec.ts`
- `apps/web/e2e/tests/remote-machines/containers/bootstrap.spec.ts`
- `apps/web/e2e/helpers/remote-machine-helper.ts`
- `docs/public/remote-machines.md`

## Dependencies

Tasks 01 to 04.

## Risks

- The container journey needs Docker.

## Parallelism

`sequential`

## Inputs

- Skills: `/e2e`, `/mobile-parity`, and `/docs-maintainer`.

## Results

```json
[
  {
    "id": "journey-desktop",
    "attempt": 1,
    "revision": "d2691d88257275cb88a8463f6b7eab6f85b7e28d+dirty",
    "digest": "1bd52a462e0e9fa6a1364a65828a0ad5c63aaae0f9cb513545499c7fa72f42ed",
    "command": "cd apps/web && pnpm e2e:run tests/remote-machines/enrollment.spec.ts",
    "observed": "3 passed on a fresh production build. The shown secret, typed with spaces and capitals, enrolls a machine; the duplicate ending is refused with its values kept; after closing, the ending works again and the old secret is rejected.",
    "evidence": [
      "~/.cache/kdev-control/runs/remote-machine-link-usability/e2e-desktop.log",
      "~/.cache/kdev-control/runs/remote-machine-link-usability/desktop-secret.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/remote-machine-link-usability/e2e-desktop.log": "80650fea014b70629bcf01a454b3f03cdc60b963e6b3aa5873ed6407a7a1042e",
      "~/.cache/kdev-control/runs/remote-machine-link-usability/desktop-secret.png": "86f98f8417248b62b8c5bfea5875a45048c20c1c9d59f90430a58100c26076da"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/remote-machine-link-usability/desktop-secret.png",
        "simplicity": "The row keeps one command, one secret, and two actions.",
        "simplicity_verdict": "pass",
        "visual": "Nothing overlaps or is cut off, and the state badge stays beside the expiry.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "journey-phone",
    "attempt": 1,
    "revision": "d2691d88257275cb88a8463f6b7eab6f85b7e28d+dirty",
    "digest": "1bd52a462e0e9fa6a1364a65828a0ad5c63aaae0f9cb513545499c7fa72f42ed",
    "command": "cd apps/web && pnpm e2e:run --project mobile-chrome tests/remote-machines/mobile-enrollment.spec.ts",
    "observed": "2 passed. Show, copy, and hide work by touch at 44 px or more, and the page does not scroll sideways. Screenshots of the form, conflict, result, and row were inspected on desktop and phone and match UI-01 to UI-04.",
    "evidence": [
      "~/.cache/kdev-control/runs/remote-machine-link-usability/e2e-phone.log",
      "~/.cache/kdev-control/runs/remote-machine-link-usability/phone-secret.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/remote-machine-link-usability/e2e-phone.log": "67221b8c78a305fbba4613d95155755be1631c45a4a49e6c582c5d8ae6e9d17a",
      "~/.cache/kdev-control/runs/remote-machine-link-usability/phone-secret.png": "ddd60139be380e97ec6b4c52c6b567130618ca36d1e6303cad4a3275afa2f0f0"
    },
    "verdict": "pass",
    "review": {
      "phone": {
        "capture": "~/.cache/kdev-control/runs/remote-machine-link-usability/phone-secret.png",
        "simplicity": "The same controls stack in one column without phone-only extras.",
        "simplicity_verdict": "pass",
        "visual": "The command wraps inside its box, buttons use the full width, and nothing overflows sideways.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "journey-container",
    "attempt": 1,
    "revision": "d2691d88257275cb88a8463f6b7eab6f85b7e28d+dirty",
    "digest": "1bd52a462e0e9fa6a1364a65828a0ad5c63aaae0f9cb513545499c7fa72f42ed",
    "command": "cd apps/web && pnpm e2e:run --project containers tests/remote-machines/containers/bootstrap.spec.ts",
    "observed": "1 passed. The download message appears, the word secret enrolls the machine, and no file is left.",
    "evidence": [
      "~/.cache/kdev-control/runs/remote-machine-link-usability/e2e-container.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/remote-machine-link-usability/e2e-container.log": "7ca14be530c10b91a24b66623f9beacc2dec36967ad3362051514e789a7c8dce"
    },
    "verdict": "pass"
  }
]
```
