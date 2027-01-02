---
created: 2027-01-02
status: implemented
requirements:
  - REQ-PLATFORM-I18N-001
system_design:
  - ../../specs/platform/system-design/i18n.md
legacy_specs: []
---

# Russian interface

## Overview

Let people select **Русский** in Appearance, use their browser preference
on first launch and return to English. Keep task content unchanged.
Follow the [language requirements](../../specs/platform/requirements/i18n.md)
and [Russian locale design](../../specs/platform/system-design/i18n.md#russian-locale).

## Delivery

The [rollout in #5787](https://github.com/kdlbs/kandev/issues/5787#issuecomment-7532269512)
started with [plural validation](../russian-plural-validation/plan.md), merged
in [#6590](https://github.com/kdlbs/kandev/pull/6590). Review the web copy
in three batches covering board and chat, settings and startup, then
integrations and Office. Run checks on the complete set. Registration
requires both the web and Go catalogs.

The translations incorporate the proposed
[board and task](https://github.com/KOMAP-KPOBOCOC/kandev/commit/7136818928097f3139818b6be948511cb56d3cda)
and [settings and integration](https://github.com/KOMAP-KPOBOCOC/kandev/commit/3049b0576fbe366196108bf9526a9f37c7fcaeae)
copy from KOMAP-KPOBOCOC. English remains the reference for changed keys.

## Risks and verification

- A singular ending also occurs at 21 and 101. Check the actual number
  when visible and the meaning of lists rendered without it.
- A failed download or a late response can leave the shell in the wrong
  language. Test cold startup, recovery, switching back and persistence.
- Verify live counts against server-rendered progress. Check saved task data
  and shared content independently of translated interface labels.

## UI mocks

The [before and after views](mocks.html) use the existing controls and
source strings. UI-01 (desktop) and UI-02 (phone) illustrate selection
and persistence under AC-PLATFORM-I18N-001.4 and .12. Keep the heading,
description, label, selector and help in the same scroll region. Preserve
keyboard focus and a 44 px phone target. UI-03 illustrates AC-PLATFORM-I18N-001.13
and .15 on the startup page. Live progress stays above the timing history.
Text can wrap without adding horizontal scrolling or another action.

## Work orders

- [x] [Task 01: Translate the web namespaces](task-01-catalogs.md)
- [x] [Task 02: Enable Russian across the interface](task-02-enable-russian.md)

## Verification results

The [catalog checks](evidence/catalogs.md), 315 web tests, 33 focused Go
tests and nine [browser cases](evidence/activation.md) passed. Two
[additional checks](evidence/recheck.md) covered the workflow controls
on desktop and phone.
