---
created: 2026-12-30
status: implemented
requirements:
  - REQ-TASKS-IMAGE-THUMBNAILS-001
  - REQ-TASKS-IMAGE-THUMBNAILS-002
  - REQ-AGENTS-RICH-OUTPUT-FILES-001
system_design:
  - ../../specs/tasks/system-design/agent-image-thumbnails.md
  - ../../specs/agents/system-design/rich-output-file-references.md
legacy_specs: []
---

# Implementation Plan: Agent image thumbnails

## Overview

Replace full-size agent images in the conversation with thumbnails, place
consecutive ones side by side, then add navigation to the preview. Task 01 is
useful alone. Task 02 depends on its tiles and fixture. Task 03 is independent:
it makes a rich-output file reference that cannot be found visible to the agent
and the user.

Evidence: one OpenCode turn stored 54 image messages. Parallel reads stored up
to four of them consecutively, 20 to 700 ms apart in most cases, with no other
row between them. Adjacency is therefore a sufficient grouping rule.

Evidence for Task 03: in a task with two repositories, an agent sent four image
previews without `repo`. The files existed inside one repository, the tool
returned "Rich output accepted.", and each card showed "Preview unavailable.".
Earlier calls in the same session that set `repo` used the same path.

## Scope

### In scope

- Tiles, strips, unavailable tiles, and no action row on image-only messages.
- Previous, Next, counter, arrow keys, and swipe across the images of a turn.
- Desktop and phone, for all agents.
- An agent warning, `repo` guidance, and a specific card message for a
  rich-output file that is not found.
- Image mocks instead of ASCII layouts in the specification guide and skills.
  Task 01 declares these guidance files; they have no product behavior.

### Out of scope

- Image delivery and storage, user attachments, clarification images.
- Choosing a repository automatically or repairing cards that already exist.
- Hiding images that the agent repeats in its final message.
- Agent profile effort settings.
- Publication is deferred to the assigned PR step.

## Technical approach

Follow the [design](../../specs/tasks/system-design/agent-image-thumbnails.md).

1. `types.ts`: add `isImageOnlyMessage`.
2. `messages/rich-blocks.tsx`, `messages/agent-message-content.tsx`: tiles and
   compact image-only messages.
3. New `image-strips.tsx`, used by `TranscriptMessageItems` in
   `message-list-native.tsx`: wrap runs of rows after `wrapCompletedRows`.
4. New `agent-image-gallery.tsx`: `collectAgentImages` and the provider.
5. New `image-gallery-controls.tsx`: controls extracted from
   `question-image-viewer.tsx`, used there and in `image-preview-dialog.tsx`.
6. `mcp/server/rich_output.go` with a check on the agentctl `Manager`: add the
   warning. `lib/rich-output/catalog.ts` and `guidance.ts`: describe `repo`.
   `use-workspace-file-preview.ts` and `file-preview-block.tsx`: show the message.
   See the [file reference design](../../specs/agents/system-design/rich-output-file-references.md).

This is the simplest sufficient approach because rows keep their identity. A new
`RenderItem` type would need changes in unread, anchor, scroll, and turn code.

## UI mocks

[Mock source](mocks.html). Rendered images are in
`apps/web/.pr-assets/mocks/agent-image-thumbnails/`. Before views follow the
current components and the reported screenshots. Sample screens are illustrative.

| View | Shows | Criteria |
| --- | --- | --- |
| UI-01 | Conversation on desktop, before and after | AC-TASKS-IMAGE-THUMBNAILS-001.1 to 001.6 |
| UI-02 | Conversation on a phone, before and after | AC-TASKS-IMAGE-THUMBNAILS-001.8 |
| UI-03 | Open preview on desktop and phone, before and after | AC-TASKS-IMAGE-THUMBNAILS-002.1 to 002.6 |
| UI-04 | Missing file card and agent result, before and after | AC-AGENTS-RICH-OUTPUT-FILES-001.1 to 001.6 |

Required structure:

- Tiles keep arrival order, wrap to further lines, and never scroll sideways.
  An unavailable image keeps a tile of the same size.
- A thinking or tool row between images starts a new strip.
- Previous and Next overlay the left and right image edges. The counter is below
  the image. The phone keeps one toolbar above the image. The image area owns
  scrolling. With one image, the handles and counter are absent.
- The missing-file message replaces the preview area. The card header and its
  actions do not change.

## Tests

| Criteria | Evidence |
| --- | --- |
| 001.2, 001.3 | `image-strips.test.tsx`: runs, breaks, turn change, append keeps rows mounted |
| 001.5, 001.6, 001.7 | `types.test.ts`, new `messages/rich-blocks.test.tsx` |
| 002.1, 002.4 | `agent-image-gallery.test.tsx`: order, numbering, stable value |
| 002.2, 002.3, 002.5, 002.6 | `image-preview-dialog.test.tsx`; existing `question-image-viewer.test.tsx` stays green |
| FILES-001.1 to 001.4 | `rich_output_files_test.go`, `manager_rich_output_files_test.go` |
| FILES-001.5 | `generate-rich-output-catalog.test.ts`, `rich-output:check` |
| FILES-001.6 | `use-workspace-file-preview.test.ts`, new `file-preview-block.test.tsx` |

## E2E tests

`e2e/tests/session/tool-result-images.spec.ts` (chromium) and
`mobile-tool-result-images.spec.ts` (mobile-chrome) gain one journey each. It
uses a new mock scenario, `tool-image-batch`: three images in one batch, a tool
call, then one image. The existing single-image journeys keep covering ACP v1,
ACP v2, reload, and the unavailable sibling (001.1, 001.4, 001.5, 001.7).

`e2e/tests/chat/rich-output.spec.ts` and `mobile-rich-output.spec.ts` extend their
"reopens the rich-output preview" case: a missing file shows the new message, and
a later expansion shows the file after it is created (FILES-001.6).

## Work orders

- [x] [Task 01: Show agent images as thumbnail strips](task-01-thumbnail-strips.md)
- [x] [Task 02: Navigate between images in the preview](task-02-preview-navigation.md)
- [x] [Task 03: Report missing rich-output files](task-03-missing-file-references.md)

## Verification results

Final candidate, uncommitted: 423 focused web tests in 17 files, focused Go tests in
four packages, type, locale, catalog, and lint checks passed. Browser journeys passed
on desktop (25) and phone (14). A full web run before the arrow restyle had three
failures in `lib/http-git-server.test.ts`, caused by Docker socket permissions.
Hosted CI has not run. Work orders hold the evidence.

## Risks

- Changing the row container can affect scroll anchoring. Rows keep their
  `msg-<id>` elements, and the browser journey checks live append and reload.
- The control extraction touches the clarification viewer. Its unit tests and
  browser journey run in Task 02.
- The short rich-output guidance has 639 of 650 allowed characters. Task 03 must
  shorten other wording to make room for `repo`.
- A user who starred an image-only message no longer sees the star.
