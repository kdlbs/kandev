---
status: active
system: platform
created: 2026-12-02
updated: 2026-12-02
owners:
  - tbd
---

# Provider diagnostic dates Requirements

## Overview

Provider diagnostics often state when a quota or limit resets, for example
`Try again on 10/7/2026 3:09 AM`. The shared sanitizer redacts local paths
before a diagnostic is shown or stored, and a slash-separated date looks like a
relative path to that redaction. The user then sees `10[path-redacted]` and
loses the only reset date the provider gave. Dates must stay readable while
real filesystem paths stay redacted.

## Requirements

### REQ-PLATFORM-PROVIDER-DIAGNOSTIC-DATES-001: Provider diagnostic dates

**Intent:** A sanitized provider diagnostic keeps a standalone calendar date
verbatim, so the user can read when a limit resets, without weakening local
path redaction.

#### Acceptance criteria

- **AC-PLATFORM-PROVIDER-DIAGNOSTIC-DATES-001.1:** A standalone calendar date
  written as `YYYY-MM-DD` or `M/D/YY`, `M/D/YYYY` (one or two digit month and
  day) survives local path redaction unchanged.
- **AC-PLATFORM-PROVIDER-DIAGNOSTIC-DATES-001.2:** Two slash dates joined by a
  hyphen in one token, such as `1/2/2025-3/4/2025`, are two dates and survive
  unchanged.
- **AC-PLATFORM-PROVIDER-DIAGNOSTIC-DATES-001.3:** A date that is part of a
  filesystem path, such as `/tmp/1/2/2025/report.txt`, or that touches a path
  separator, is still redacted together with that path.
- **AC-PLATFORM-PROVIDER-DIAGNOSTIC-DATES-001.4:** The temporary placeholder
  used to protect dates never collides with text already present in the
  diagnostic, and no placeholder remains in the sanitized output.
- **AC-PLATFORM-PROVIDER-DIAGNOSTIC-DATES-001.5:** If the provider-message byte
  cap falls inside a preserved slash date, the sanitizer ends output before
  that date. Re-sanitizing the bounded output does not change it.
