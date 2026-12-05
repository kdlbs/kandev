---
created: 2026-12-02
status: complete
requirements:
  - REQ-PLATFORM-PROVIDER-DIAGNOSTIC-DATES-001
system_design:
  - ../../specs/platform/system-design/provider-diagnostic-dates.md
legacy_specs: []
---

# Implementation Plan: Provider Diagnostic Dates

## Overview

The shared sanitizer `redactLocalPaths` in
`apps/backend/internal/common/securityutil/sanitize.go` treats `10/7/2026` as a
relative path and turns it into `10[path-redacted]`. Provider quota notices lose
their reset date as a result.

The fix protects valid standalone slash dates before path redaction and
restores them after. Path context across the complete token takes priority, so
date-shaped filenames and path continuations remain redacted. Date-prefixed
relative paths are redacted explicitly. The mask prefix is extended until it
does not occur in the input, and quoted markers keep later path rules from
consuming them. The provider-message byte cap runs after redaction and does not
split a preserved date.

No API, schema, setting, or frontend change is required.

## Tasks

- [task-01-preserve-diagnostic-dates.md](task-01-preserve-diagnostic-dates.md)
