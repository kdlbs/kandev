---
status: draft
system: tasks
requirements:
  - REQ-TASKS-IMAGE-THUMBNAILS-001
  - REQ-TASKS-IMAGE-THUMBNAILS-002
---

# Agent image thumbnails design

## Boundary

This is a web presentation change. [Tool result images](tool-result-images.md)
already delivers each image as an agent message with `content_blocks`, for every
agent and protocol version. No backend, protocol, or storage change is needed.

| Requirement | Sections |
| --- | --- |
| REQ-TASKS-IMAGE-THUMBNAILS-001 | Tiles, Strips |
| REQ-TASKS-IMAGE-THUMBNAILS-002 | Gallery, Preview controls |

## Tiles

`RichBlocks` in `messages/rich-blocks.tsx` renders all image blocks of a message
in one wrapping flex row, without the current card and "Image" heading. A tile is
144x96px, or 104x72px below the phone breakpoint, with `object-contain` on a muted
background. The fixed box prevents layout shift during decoding. A block without
`data` and `uri` renders the existing `task:failedToLoadPreview` status in the
same box. Resource links keep their current layout.

`isImageOnlyMessage` in `components/task/chat/types.ts` is the shared predicate:
an agent `message` or `content` row with blank text, at least one image block,
and no thinking, todos, diff, or resource link. `AgentMessageContent` omits the
Markdown body and `MessageActions` for these messages, and `ChatMessage` omits
the phone action disclosure.

## Strips

Keep `RenderItem` unchanged. Unread boundaries, reading anchors, completed
turns, and scroll targets identify rows by message ID, so a new grouped item type
would need changes in each of them.

`TranscriptMessageItems` in `message-list-native.tsx` builds one element per
item. After `wrapCompletedRows`, a pure helper wraps each run of consecutive
image-only rows of one turn in a flex-wrap container. Each row keeps its key and
`msg-<id>` element. A row that carries the unread divider, a changed-files card,
or a changed-files fallback is not placed in a shared strip.

The helper runs on the final `items`. Timeline loading merges activity rows after
`groupActivityMessages`, in `projectChatRows`. Grouping earlier would join
images from different steps.

A strip exists from its first image and is keyed by that message ID, so a later
image appends without remounting earlier rows. This keeps an open preview open.
No timing rule is used: parallel tool results are already adjacent.

Office and simple task transcripts render flat message lists. They receive tiles
and navigation, but not strips across messages.

## Gallery

`collectAgentImages(messages)` returns the available images for each turn, in
message order and then block order. An entry has the ID
`<message ID>:<block index>`, source, and numbered alternative text. Messages
without a turn form their own gallery. Images of one subagent call form a separate
gallery, because the transcript shows them inside that call, not in the turn.

A context provider around each transcript supplies this map. Its value must keep
its identity while the image messages are unchanged. Otherwise each streamed
token would render every image again. `RichBlocks` reads the entries of its turn.
Without a provider, the gallery contains the images of that message.

## Preview controls

`ImagePreviewDialog` accepts an optional gallery and initial image ID. It holds
the current ID, sets it on each opening, and falls back to the opener's image if
the ID disappears. `ImageInspection` is keyed by source, which already resets Fit.

Extract the Previous and Next handles, the counter, and swipe handling from
`question-image-viewer.tsx` to a shared module that both viewers use. Reuse
`swipeDirection` and the existing previous, next, and counter labels. The
question viewer keeps its registration, focus, and Escape contracts.

Arrow keys step unless the event comes from the canvas in Actual size. Radix
returns focus to the opener. Other `ImagePreviewDialog` callers pass no gallery
and do not change.

Handles are round. Where the device supports hover they are transparent until the
pointer is over the image area or a handle has keyboard focus.

Below the phone breakpoint, handles use the question viewer's 48px size and
overlay the image edges. The single toolbar row stays as specified in
[shared image inspection](../../agents/system-design/shared-image-inspection.md#phone-controls).

## Failure and performance

An unavailable block is not in the gallery and does not affect numbering. An
image that fails to decode remains dismissible and steppable. Thumbnails use the
loaded image data and issue no request. Images decode asynchronously.

## Verification

Unit tests cover the predicate, strip boundaries, gallery order, and context
identity. Component tests cover stepping and focus. Browser tests cover live
delivery, reload, and geometry on desktop and phone.

## Implementation plan

- [Agent image thumbnails](../../../plans/agent-image-thumbnails/plan.md)
