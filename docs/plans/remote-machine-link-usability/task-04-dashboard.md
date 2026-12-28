---
id: "04-dashboard"
specification_version: 1
title: "Link ending field and Show secret"
status: done
wave: 3
depends_on: ["01-word-secret", "02-link-endings"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-MACHINE-ENROLL-001
  - REQ-EXECUTORS-MACHINE-ENROLL-007
acceptance_criteria:
  - AC-EXECUTORS-MACHINE-ENROLL-001.2
  - AC-EXECUTORS-MACHINE-ENROLL-001.8
  - AC-EXECUTORS-MACHINE-ENROLL-001.9
  - AC-EXECUTORS-MACHINE-ENROLL-007.1
  - AC-EXECUTORS-MACHINE-ENROLL-007.3
system_design:
  - ../../specs/executors/system-design/remote-machine-enrollment.md
---

# Task 04: Link ending field and Show secret

## Summary

Add the optional link ending to the New link form and a Show secret control to
each active link, on desktop and phone, in every locale.

## In scope

- The ending field with its address preview, shape message, and in-use error on
  the field.
- Show secret and Hide secret with a copy button, loading state, and errors.
- Link rows identified by link ID.
- Copy changes that remove "shown once", in every locale.

## Out of scope

- Any change to machine rows.

## Acceptance

- A failed creation keeps every entered value.
- The secret is requested only on demand, is never in the store, and disappears
  when the link ends.
- Copy exists in every locale and unrelated catalogs are unchanged.

## ASCII UI preview

From [plan.md](plan.md#ascii-ui-preview).

`UI-01: New link dialog, form step` (Settings, Executors, Remote machines, New
link; one ending typed):

```text
+------------------------- New link ---------------------------+
| Any number of machines can use one link until it expires or  |
| you close it.                                                |
| Label            [ Lab boxes                               ] |
| Workspace        [ Core                                  v ] |
| Expires after    [ 1 hour                                v ] |
| Kandev address   [ https://kandev.example                  ] |
| Link ending (optional)                                       |
|                  [ lab-boxes                               ] |
|   https://kandev.example/m/lab-boxes                         |
|   3 to 32 lowercase letters, numbers, or dashes. Leave blank |
|   for a random ending.                                       |
|                                    [Cancel]  [Create link]   |
+--------------------------------------------------------------+
```

With a blank ending the address line is absent. An error replaces the help text
under the field: "This ending is in use by an active link. Choose another, or
close that link first."

`UI-02: New link dialog, result step` (changed region only):

```text
| Shared secret (enter it when the machine asks)               |
|  maple-river-candle-fox                             [Copy]   |
|  You can show it again from the link while it is active.     |
```

`UI-03: Active link row` (before and after selecting Show secret):

```text
| Lab boxes   Workspace: Core   Expires 15:42         active   |
|  curl -fsS https://kandev.example/m/lab-boxes | sh  [Copy]   |
|  > Download the helper instead (4 platforms, SHA-256)        |
|  3 machines                   [Show secret]  [Close link]    |

|  Shared secret                                               |
|  maple-river-candle-fox                             [Copy]   |
|  3 machines                   [Hide secret]  [Close link]    |
```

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

Applies to AC-001.2, AC-001.8, AC-001.9, AC-007.1, and AC-007.3. Task 05 proves the
phone layout (AC-007.2).

## Scenarios

```json
{
 "version": 1,
 "inputs": [
  "apps/web/components/settings/remote-machines/new-link-dialog.tsx",
  "apps/web/components/settings/remote-machines/link-list.tsx",
  "apps/web/components/settings/remote-machines/link-secret.tsx",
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
   "id": "ending-field",
   "ac": [
    "AC-EXECUTORS-MACHINE-ENROLL-001.8",
    "AC-EXECUTORS-MACHINE-ENROLL-001.9"
   ],
   "owner": "04-dashboard",
   "setup": "the open form",
   "action": "type a bad ending, then a valid one, submit, and receive code-in-use",
   "expected": "the shape message, then the address preview; after the conflict the error is on the field and all values remain",
   "check": "remote-machines.test.tsx, presentation.test.ts",
   "surfaces": [
    "desktop"
   ]
  },
  {
   "id": "show-secret",
   "ac": [
    "AC-EXECUTORS-MACHINE-ENROLL-001.2"
   ],
   "owner": "04-dashboard",
   "setup": "an active link in the list",
   "action": "select Show secret, then Hide secret; repeat with a failing request; then let the link close",
   "expected": "one request per show, the secret with a copy button, a translated error on failure, and nothing shown after the link ends; the store never holds it",
   "check": "remote-machines.test.tsx",
   "surfaces": [
    "desktop"
   ]
  },
  {
   "id": "copy-and-locales",
   "ac": [
    "AC-EXECUTORS-MACHINE-ENROLL-007.1",
    "AC-EXECUTORS-MACHINE-ENROLL-007.3"
   ],
   "owner": "04-dashboard",
   "setup": "all catalogs",
   "action": "run the localization checks",
   "expected": "no missing key, and no text says that the secret is shown once",
   "check": "i18n:check, lint:i18n, and a search for the old wording",
   "surfaces": []
  }
 ]
}
```

## Verification

```bash
(cd apps/web && pnpm exec vitest run components/settings/remote-machines lib/remote-machines lib/api/domains)
(cd apps/web && pnpm run typecheck && pnpm run lint && pnpm run lint:i18n && pnpm run i18n:check)
```

## Files likely touched

- `apps/web/components/settings/remote-machines/new-link-dialog.tsx`
- `apps/web/components/settings/remote-machines/link-list.tsx`
- `apps/web/components/settings/remote-machines/link-secret.tsx`
- `apps/web/components/settings/remote-machines/remote-machines.test.tsx`
- `apps/web/lib/remote-machines/presentation.ts`
- `apps/web/lib/remote-machines/presentation.test.ts`
- `apps/web/lib/api/domains/remote-machines-api.ts`
- `apps/web/lib/types/http-remote-machines.ts`
- `apps/web/src/locales/en/executors.json`
- `apps/web/src/locales/fr/executors.json`
- `apps/web/src/locales/ja/executors.json`
- `apps/web/src/locales/ko/executors.json`
- `apps/web/src/locales/pt-pt/executors.json`
- `apps/web/src/locales/zh-cn/executors.json`
- `apps/web/src/locales/zh-hk/executors.json`
- `apps/web/src/locales/zh-tw/executors.json`
- `apps/web/src/locales/pseudo/executors.json`

## Dependencies

Tasks 01 and 02.

## Risks

- The i18n generators touch unrelated catalogs. Revert those before committing.

## Parallelism

`sequential` after Task 02.

## Inputs

- Design: Frontend.
- `apps/web/UI-COMPONENTS.md`, `apps/web/LOCALIZATION.md`, and `/mobile-parity`.
- Shared `apps/web/components/copy-value.tsx`.

## Results

```json
[
  {
    "id": "ending-field",
    "attempt": 1,
    "revision": "d2691d88257275cb88a8463f6b7eab6f85b7e28d+dirty",
    "digest": "cdba5a012a5eaa96d99767b30290e8da52a3951b5cf602d32981af953b6dc21e",
    "command": "cd apps/web && pnpm exec vitest run components/settings/remote-machines lib/remote-machines lib/api/domains --reporter=verbose",
    "observed": "RED: the field did not exist. GREEN: shape message, address preview, and the in-use error on the field with every value kept.",
    "evidence": [
      "~/.cache/kdev-control/runs/remote-machine-link-usability/web-unit.log",
      "~/.cache/kdev-control/runs/remote-machine-link-usability/desktop-conflict.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/remote-machine-link-usability/web-unit.log": "f301dc653f0068e05897a09376682b3b170434e0e06dfab7f0e67ff9f267ef0c",
      "~/.cache/kdev-control/runs/remote-machine-link-usability/desktop-conflict.png": "fe96958cf81070568795871d186b49de21f15821e69dc609021f9b1a6772b1ed"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/remote-machine-link-usability/desktop-conflict.png",
        "simplicity": "One optional field with a live address preview. The conflict message sits under the field that caused it.",
        "simplicity_verdict": "pass",
        "visual": "The field matches its neighbours in spacing and width. The error is readable and the entered values stay visible.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "show-secret",
    "attempt": 1,
    "revision": "d2691d88257275cb88a8463f6b7eab6f85b7e28d+dirty",
    "digest": "cdba5a012a5eaa96d99767b30290e8da52a3951b5cf602d32981af953b6dc21e",
    "command": "cd apps/web && pnpm exec vitest run components/settings/remote-machines lib/remote-machines lib/api/domains --reporter=verbose",
    "observed": "RED: the button did not exist. GREEN: one request per show, a copy button, a translated error on failure, and nothing shown after the link ends.",
    "evidence": [
      "~/.cache/kdev-control/runs/remote-machine-link-usability/web-unit.log",
      "~/.cache/kdev-control/runs/remote-machine-link-usability/desktop-secret.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/remote-machine-link-usability/web-unit.log": "f301dc653f0068e05897a09376682b3b170434e0e06dfab7f0e67ff9f267ef0c",
      "~/.cache/kdev-control/runs/remote-machine-link-usability/desktop-secret.png": "86f98f8417248b62b8c5bfea5875a45048c20c1c9d59f90430a58100c26076da"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/remote-machine-link-usability/desktop-secret.png",
        "simplicity": "One button toggles the secret, which reuses the copy box of the command.",
        "simplicity_verdict": "pass",
        "visual": "The secret lines up with the command box, and the actions stay on one row beside the machine count.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "copy-and-locales",
    "attempt": 1,
    "revision": "d2691d88257275cb88a8463f6b7eab6f85b7e28d+dirty",
    "digest": "cdba5a012a5eaa96d99767b30290e8da52a3951b5cf602d32981af953b6dc21e",
    "command": "cd apps/web && pnpm run lint:i18n && pnpm run i18n:check, and a search for the old wording",
    "observed": "Every catalog is complete and no text says that the secret is shown once.",
    "evidence": [
      "~/.cache/kdev-control/runs/remote-machine-link-usability/web-i18n.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/remote-machine-link-usability/web-i18n.log": "b79b2d821a4842c0a7034fc6ec20db55c180ec3855adc955efd9e2aac117b101"
    },
    "verdict": "pass"
  }
]
```
