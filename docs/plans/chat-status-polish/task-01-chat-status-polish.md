---
id: "01-chat-status-polish"
title: "Polish chat status and composer indicators"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-002
acceptance_criteria:
  - AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-002.1
  - AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-002.8
system_design:
  - ../../specs/platform/system-design/delivery-storage-diagnostics.md
---

# Task 01: Polish chat status and composer indicators

## Scope

- Restyle the existing storage warning as a neutral strip with an amber badge.
  Keep the localized disk usage phrase available to assistive technology.
- Center the Working spinner alongside its label.
- Give reasoning effort room in the model button. Shorten long model names
  first when space is limited.

The phone uses the same notice row with larger touch targets. Long labels can
wrap and free space is available in Details.

## Verification

Run the focused storage notice and model picker Vitest suites. Run the existing
storage advisory scenarios in Chromium and mobile Chrome to check the usage
badge, details, and clearance. In mobile Chrome, verify that a long model name
can shorten while the reasoning effort stays readable.

## Results

The focused Vitest suites passed all 41 tests. Changed-file lint and the PR
documentation coverage evaluator passed.
The managed desktop and phone storage scenarios passed, including the badge's
accessible name. The phone model picker scenario passed with a long model name.

```sh
pnpm --dir apps/web e2e:run --host --reuse-build --shards 1 --project mobile-chrome tests/session/mobile-delivery-storage-diagnostics.spec.ts tests/chat/mobile-model-selector.spec.ts --grep 'keeps the phone advisory compact|keeps the reasoning effort readable'
pnpm --dir apps/web e2e:run --host --no-build --shards 1 --project chromium tests/session/delivery-storage-diagnostics.spec.ts --grep 'shows a live 90% advisory'
```
