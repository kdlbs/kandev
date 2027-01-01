---
created: 2027-01-01
status: implemented
requirements:
  - REQ-PLATFORM-I18N-001
system_design:
  - ../../specs/platform/system-design/i18n.md
legacy_specs: []
---

# Russian plural validation

## Overview

The existing checker allows additional plural categories but accepts an
incomplete Russian pair. The advisory report lists legitimate additional
forms as unexpected. Resolve both problems before reviewing the catalogs
as requested in [#5787](https://github.com/kdlbs/kandev/issues/5787#issuecomment-7532269512).

## Decisions

Keep the [validation rule](../../specs/platform/system-design/i18n.md#plural-validation)
independent of language registration. Requiring every CLDR category in every
language would change the rules for existing catalogs. Only Russian gains
a completeness check. The report continues to count English keys.

## Verification

Use isolated fixtures to demonstrate missing keys, validate numeric
singulars and distinguish valid extra forms from typos. Run both commands
on the shipped catalogs to check compatibility. No interface changes.

## Work orders

- [x] [Task 01: Validate Russian plural forms](task-01-plural-validation.md)

## Verification results

All 40 focused tests passed. Both commands passed on the seven shipped
translations. See the [verification record](evidence/checks.md) and the
[shared registry follow-up](evidence/verbatim.md).
