---
created: 2026-12-27
status: implemented
requirements:
  - REQ-TASKS-TOOL-IMAGES-001
system_design:
  - ../../specs/tasks/system-design/tool-result-images.md
legacy_specs: []
---

# Implementation plan: Tool result images

## Overview

One sequential vertical repair preserves typed tool images through bounded
transport and canonical conversation projection, then reuses the chat viewer.
The confirmed incident is a Codex ACP completion carrying a full PNG while
persisted chat exposes only a truncated generic output preview.

## Scope

Preserve supported image blocks, original turn ownership, replay idempotency,
live/reload display and explicit unavailable outcomes. No new provider, asset
service, historical backfill or arbitrary URI fetching. The user authorized implementation and PR publication.

## Technical approach

Follow the [design](../../specs/tasks/system-design/tool-result-images.md).
Preserve typed image payloads before display budgeting; cover durable and legacy
projection. Reuse normal assistant content_blocks messages and RichBlocks.
ACP typed blocks are supported; untyped output remains generic. Existing text
and message images remain unchanged. App-server mapping is not added here.

## UI preview

UI-01: Task conversation, completed image tool, desktop and phone.
The same single-column composition applies on both; the image fits the available
width and opens the existing preview dialog. Structural requirement: the image
remains visible while tool details are collapsed. Spacing is illustrative.

Before: collapsed tool details followed by answer text, with no image.
After: collapsed tool details, answer text and visible image preview in arrival
order within the original turn. Image-only messages have no empty-text label.
Invalid image: an explicit unavailable notice occupies the image position.

## Tests

AC 001.1/001.4: typed ACP image and text controls; full incident-sized payload
survives display budgeting. AC 001.2: durable database readback, duplicate replay,
late original-turn result and legacy projection. AC 001.3: invalid and oversized
image plus successful sibling. Exact tests and commands are in Task 01.

## E2E tests

New e2e/tests/session/tool-result-images.spec.ts exercises AC 001.1 through
001.4 with a mock image tool, live display, collapsed tool, preview interaction,
reload and replay. Capture desktop and phone states using the managed runner.

## Work orders

- [x] [Task 01: Preserve and display tool images](task-01-tool-images.md)

- [x] [Task 02: Publish the verified image repair](task-02-publication.md)

- [x] [Task 03: Cover ACP v2 and rejected image variants](task-03-acp-v2-images.md)

## Verification results

Focused backend regressions, 47 existing chat tests and managed desktop/phone
journeys pass. Captures confirm image visibility, unavailable siblings and the
existing preview; keyboard/touch activation, focus return and reload are covered.
Task 01 retains hashed evidence and the initial failures. Hosted CI and
independent review remain pending until the PR is reviewed.

## Risks

Display budgets can omit binary content before projection. Both canonical and
legacy delivery must be covered. Late results must not affect a successor turn.
No automatic historical recovery is promised.
