---
created: 2026-12-21
status: implemented
requirements:
  - REQ-PLATFORM-SESSION-CONFIG-CROSS-AGENT-RECONCILE-001
system_design:
  - ../../specs/platform/system-design/session-config-cross-agent-reconcile.md
legacy_specs: []
---

# Restore boolean session settings

## Overview

Codex previously advertised Fast mode as a select with value `off`. Three
resume updates showed boolean false. Kandev passed the old token to the ACP
v2 validator, which rejected it locally. The runtime failure list triggered
a warning even though the saved preference was already effective.

## Scope

Restore profile and runtime booleans during ordinary startup and resume.
Keep existing recovery restrictions, storage, live edits and warning rendering.

## Technical approach

Platform owns the match between saved intent and the active provider catalog.
Use one shared comparison after filtering in the lifecycle package. Keep
`configValue` strict. Track whether profile replay invalidated the initial
value before runtime replay. One order covers both layers because they share
the catalog and the runtime layer wins.

| Provider and transport | Advertised option | Replay | Evidence |
| --- | --- | --- | --- |
| Codex ACP v2 | boolean fast-mode | Skip off when false | Resume event and setter capture |
| Any agent using shared replay | boolean with another ID | Send canonical value on mismatch or unknown state | Mock agent request |
| ACP select providers | literal on/off | Preserve token | Mock agent request |
| Any provider | unverified ID | Defer without warning | Existing filter test |

## Tests

In `apps/backend/internal/agent/runtime/lifecycle/session_runtime_layers_test.go`,
extend `TestApplyRuntimeSessionLayersFiltersUnadvertisedOptions` for literals
and rejection. Add `TestInitializeAndPromptWithLayersBooleanReplay` there
for the full resume path, including profile precedence and failure publication.
These cover criteria .2, .3 and .10.

## E2E tests

Exercise resume through the mock agent WebSocket and inspect the startup
failure event consumed by the orchestrator before the prompt. No layout or
client logic changes on desktop or phone. No live credentials required.

## Work orders

- [x] [Task 01. Restore boolean settings](task-01-restore-booleans.md)

## Verification results

The focused Go command in [Task 01](task-01-restore-booleans.md#verification) reproduced the legacy writes before the fix. All three test groups passed after the fix. Go formatting, specification validation and `git diff --check` passed.

## Risks

A stale match after a profile write can silently override the user's preference.
An unsupported alias must still reach normal validation.
