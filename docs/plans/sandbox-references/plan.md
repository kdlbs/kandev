---
created: 2026-12-15
status: implemented
requirements:
  - REQ-AGENTS-CHAT-ARTIFACT-LINKS-002
system_design:
  - ../../specs/agents/system-design/chat-artifact-links.md
legacy_specs: []
---

# Resolve sandbox references in agent replies

## Overview

The saved reply used a sandbox name that omitted the workspace .kandev
directory. Markdown removed the destination, leaving a broken image.
The native preview had a valid workspace path. Matching bytes during
diagnosis cannot establish a lasting general mapping rule.

## Scope and technical approach

Follow the [requirements](../../specs/agents/requirements/chat-artifact-links.md)
and [design](../../specs/agents/system-design/chat-artifact-links.md).
Use accepted native preview records to resolve exact names in agent Markdown.
Handle stripped images even without a record. Leave unrelated rendering,
stored transcripts, mounts and file permissions unchanged.

## ASCII UI preview

UI-01 covers 002.2 and 002.3 in scrolling task Chat. Brackets indicate
actions. Reuse localized status text and existing viewer controls.
Spacing and labels are illustrative. Unavailable content has no focus stop.

```text
Desktop Chat                       | File viewer after activation
  Loading...                       |
  [Picker thumbnail] [Open picker] | repos-v2.png   [Close]
  Picker (unavailable)             | [image]
  Related files                    |

Phone Chat                         Phone file viewer
  [Picker thumbnail]               [Back] repos-v2.png
  [Open picker]          ->        [image]
  Picker (unavailable)
  Related files
```

Open picker uses the file viewer. The thumbnail keeps its image dialog.
Close or Back returns to the same conversation. Long labels wrap on phone.

## Work orders

- [x] Wave 1, [01 Resolve published references](task-01-resolve-references.md).
  One vertical change keeps alias validation, consumption and replay together.

## Tests

Extend catalog conformance, Markdown and session replay tests. Share the
successful and rejected case fixtures across the consumer and publisher.

## E2E tests

Extend desktop and mobile local Markdown scenarios for live, restored and
unavailable states. See [scenario checks](task-01-resolve-references.md#verification).

## Risks and open questions

An agent that chooses a different export name must declare it. Missing
history, lost workspace files or ambiguous repositories can prevent preview.
No open product decision blocks this scope.

## Verification results

Implemented 2026-12-15. Shared catalog conformance includes canonical,
malformed and legacy FilePreview cases and passes in Go and Vitest. Focused
web suites cover live and hydrated turn-local publication resolution,
conflicts, rejected schemes, normal missing-file errors and preserved
workspace links/images. Desktop and mobile local Markdown E2E scenarios pass
with published short aliases live, after reload and from an initial window
that omits the earlier publication card. Generated catalog checks, web
typecheck, lint, documentation validation and specification lint pass. See
[Task 01 results](task-01-resolve-references.md#results).
