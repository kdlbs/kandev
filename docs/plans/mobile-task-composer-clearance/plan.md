---
created: 2026-12-16
status: implemented
requirements:
  - REQ-UI-PHONE-COMPOSER-001
system_design:
  - ../../specs/ui/system-design/phone-composer-actions.md
legacy_specs: []
---

# Keep the phone task composer above the keyboard

## Overview

On `b6c93146a`, the managed task composer ended at y=703 in a
393 × 720 layout. A simulated overlay keyboard reduced the visible bottom
to y=420. The editor and Send stayed below it. A temporary bottom inset
moved the composer to y=503 after the visible bottom moved to y=520.
The draft stayed in the editor. The same cutoff was observed in the build
for the mobile task navigation PR.

## Scope

The repair covers vertical clearance for the managed composer in task Chat.
Quick Chat, composer action order, and draft or submission policy are outside
this work order.

## Technical approach

`MobilePanelArea` already reads `useVisualViewportOffset` and applies keyboard
clearance to passthrough Chat. Reuse that bottom clearance calculation for
managed Chat when the hook detects a keyboard. Keep the in-flow composer
mounted and let the existing transcript scroll area take the height change.
The header still provides Views. On desktop, the task workbench hosts Chat
and its composer inside the existing dock panel.

## ASCII UI preview

UI-01 is task Chat with the overlay keyboard open. The editor and action row
stay visible while the transcript scrolls above them.

```text
Phone task Chat
[Task title                       Views]
[           Transcript scrolls          ]
[                Draft                  ]
[Attach  Model             More    Send]
[          On-screen keyboard           ]
```

UI-02 is desktop task Chat. The composer remains at the bottom of its dock
panel and the transcript owns scrolling.

```text
Desktop task workbench
[Task header                               ]
[Chat panel                 ][Other panels ]
[Transcript scrolls         ][             ]
[Composer and Send          ][             ]
```

The rows illustrate placement. Existing labels, spacing, and hit areas come
from the composer. UI-01 maps to `AC-UI-PHONE-COMPOSER-001.8`.

## Tests

The work order extends the existing phone composer viewport spec. It checks
reachability before Playwright scrolls Send into view, and checks that a
single tap submits the existing draft. Reuse the desktop composer,
passthrough composer, and restored Canvas checks for surrounding behavior.

## Work orders

- [x] [Task 01: Apply the phone keyboard inset to managed task Chat](task-01-clearance.md)

## Verification results

The isolated Chromium probe reproduced the cutoff on the navigation PR build
and `b6c93146a`. With the keyboard closed, the short draft and Send fit at 320,
360, and 393 CSS pixels. After the repair, the Pixel 5 regression kept the
composer above the simulated keyboard and sent the draft once. All 15 phone
cases, one desktop case, and 42 unit tests passed across the focused runs.
See the [work order results](task-01-clearance.md#results) for the two browser
retries, local fixture workaround, and screenshots.

## Risks

Applying both the safe area and the full keyboard occlusion would leave a gap.
Using the visual height alone would misplace the composer when the browser
pans the visible area. The regression will exercise both geometry changes.
