---
status: current
system: tasks
requirements:
  - REQ-TASKS-TOOL-IMAGES-001
---

# Tool result images design

## Ownership and mapping

REQ-TASKS-TOOL-IMAGES-001 is implemented by preserving typed image content in
the conversation projection and using the existing RichBlocks image viewer.
Reuse platform durable inbox/replay and task message payload storage; do not
introduce a second asset service or a schema migration solely for this fix.

## Evidence and boundaries

The reported Codex ACP completion contains an image/png block plus duplicate
base64 in rawOutput.result. The adapter's convertToolCallContents preserves
that typed block. Current task projection consumes normalized tool payloads
without projecting ToolCallContents into chat content_blocks.
The generic preview therefore survives while the image does not.
The original incident image is approximately 1.87 million base64 characters.

## Flow

1. Each ACP adapter (v1 and v2) uses the shared image helper to split typed images into standalone message_chunk events
   before generic tool-display budgeting can omit binary content. Each image
   receives a stable protocol message ID; backend canonical IDs retain session
   and stream scope.
   Do not infer images from arbitrary strings or a tool title.
2. Retain the complete image through journal/inbox projection using the existing
   streams.ContentBlock carrier. Remove only the matching duplicate image bytes
   from normalized generic output, preserving status and nonbinary metadata.
3. Project a normal assistant image message with content_blocks in the original
   turn, alongside the tool card. Cover canonical durable projection in
   task/repository/sqlite and the legacy orchestrator/message-service route.
   Bind identity to session, originating tool occurrence and image content digest;
   repeated frames update the same effect. Separate tool occurrences remain
   separate even when their image bytes match. Retired-tool tracking retains
   the originating prompt generation, cleared alongside the retired identity
   on reuse or native-session replacement; a late update cannot substitute the
   current prompt generation.
4. Commit image message and projection cursor atomically on the durable path.
   Publish the resulting canonical message through existing live delivery.
   Carry its committed conversation receipt into the stream notification so
   subscribers receive the image delta without a conversation reset.
   Late results use the resolved original turn and do not wake or create a turn.
5. RichBlocks and ImagePreviewDialog render the resulting message on desktop
   and phone. No generation-specific renderer or new controls are needed.

## Bounds and failure behavior

Preserve the 1536 KiB tool-display budget and 2 MiB event cap. Standalone
image envelopes reserve 128 KiB for non-image fields. PNG, JPEG, GIF and WebP
inline images are accepted up to 40 million pixels after full decoding. The
decoded bytes determine the media type. An image above the envelope limit is
re-encoded as a JPEG, scaled down until it fits, on a white background. Actual journal
limits are checked again before persistence; a rejected image keeps its message
identity but has an empty image block, rendered with the existing localized
preview-unavailable copy. Validate complete
base64 and supported image MIME before projection. Never truncate binary data
into an apparently valid image. The incident-sized PNG must pass unchanged. Keep successful siblings and tool text. Do not fetch a
provider URI or depend on savedPath, which can refer to another executor.
Reuse existing message payload externalization for large retained content.
Only emit sanitized type/size/reason diagnostics, never image bytes.

## Protocol versions

ACP v2 tool content is cumulative, so each later patch repeats earlier images.
The v2 adapter records the prompt that opened each tool occurrence and the image
identities that it delivered. It delivers each image once, under that prompt.
A settled call that becomes active again is a new occurrence with its own image
identity, also within one prompt. The restart drops the retained images and raw
output of the earlier occurrence. Assistant message
snapshots deliver only the images that earlier chunks did not contain.

## Compatibility

ACP typed image blocks are the supported input, tested using the observed Codex
shape and a provider-neutral typed block. No claim is made for native app-server
image events without such a mapping. Text-only and existing message-image paths
retain their existing behavior. Historical truncated previews cannot restore
missing bytes and are not backfilled automatically.

## Verification

Focused adapter/budget and durable projection tests cover full bytes, replay,
late original-turn attribution, multiple images and invalid data. A managed
browser journey covers live delivery, reload, collapsed tools and image preview
at desktop and phone widths. See the linked implementation package.

## Implementation plans

- [Tool result images](../../../plans/tool-result-images/plan.md)
