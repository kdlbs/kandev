---
status: current
system: platform
requirements:
  - REQ-PLATFORM-PROVIDER-DIAGNOSTIC-DATES-001
created: 2026-12-02
updated: 2026-12-02
owners:
  - kandev
---

# Provider diagnostic dates System Design

## Purpose and boundaries

Platform owns the shared sanitization contract for provider diagnostic text.
This design preserves actionable dates while keeping local paths and sensitive
values redacted. It does not change provider classification or error ownership.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-PLATFORM-PROVIDER-DIAGNOSTIC-DATES-001` | [Sanitization flow](#sanitization-flow) |

## Components and responsibilities

- `securityutil.SanitizeFullUnbounded` applies the shared full redaction rules.
  Its local-path pass protects eligible standalone slash dates with temporary
  markers, gives path context in the complete token priority, redacts paths,
  then restores the dates.
- `streams.SanitizeProviderMessage` applies that shared pass, strips URLs and
  workspace/session/run identifiers, normalizes whitespace, and bounds the
  result to `MaxProviderMessageBytes`.
- ACP adapters and runtime event handlers call the same provider-message
  sanitizer before they create or retain diagnostic text.

## Sanitization flow

Provider error or event text flows through `streams.SanitizeProviderMessage`
before it enters a `streams.ProviderError` or diagnostic event. The process
manager carries that bounded, sanitized value to the runtime. The orchestrator
and lifecycle handlers may sanitize it again before they project or retain it.
The sanitizer is idempotent for its output.

The path pass preserves only valid slash dates with a two- or four-digit year
when no other path separator appears in that whitespace-delimited token. A
date-shaped filename or a date followed by a path segment stays ineligible.
Date-prefixed relative paths such as `2026-10-07/report.txt` are redacted. The
temporary markers are collision-free, remain inside quotes while path rules
run, and are restored before output.

The provider-message byte cap applies after redaction. If the cap falls inside
a slash date, the sanitizer ends output before that date. It also keeps the
output on a UTF-8 rune boundary. No new persisted field or date state is added;
existing event and storage owners keep the sanitized message they already
receive.
