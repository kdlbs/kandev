---
created: 2026-12-27
status: implemented
legacy_specs: []
requirements:
  - REQ-PLUGINS-PACKAGE-INTEGRITY-002
system_design:
  - ../../specs/plugins/system-design/package-integrity.md
---

# Runtime plugin archive limits

Session Cost 0.13.0 unpacked to 212.4 MiB. The stream budget interrupted an executable and surfaced an unexpected EOF. Raise the direct install limit while retaining the shared catalog's compatibility ceiling.

## Work orders

- [x] [Task 01: Bound archive installation and registry verification](task-01-archive-budgets.md)

## Verification results

The direct installer accepts the original archive. Registry verification rejects it and accepts the 176.2 MiB rebuild.
