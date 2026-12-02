---
created: 2026-12-02
status: complete
requirements:
  - REQ-PLATFORM-PROVIDER-DIAGNOSTIC-DATES-001
system_design: []
legacy_specs: []
---

# Implementation Plan: Provider Diagnostic Dates

## Overview

The shared sanitizer `redactLocalPaths` in
`apps/backend/internal/common/securityutil/sanitize.go` treats `10/7/2026` as a
relative path and turns it into `10[path-redacted]`. Provider quota notices lose
their reset date as a result.

The fix masks standalone dates before path redaction and restores them after.
A date is standalone only when its token has no earlier path separator and no
separator touches the date itself, so a date inside a real path is still
redacted with that path. The mask prefix is extended until it does not occur in
the input, and each placeholder ends with a terminator so indexes cannot be
confused.

No API, schema, setting, or frontend change is required.

## Tasks

- [task-01-preserve-diagnostic-dates.md](task-01-preserve-diagnostic-dates.md)
