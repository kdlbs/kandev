---
status: current
system: agents
requirements:
  - REQ-AGENTS-CHAT-ARTIFACT-LINKS-001
  - REQ-AGENTS-CHAT-ARTIFACT-LINKS-002
created: 2026-12-14
owners:
  - kandev
---

# Chat artifact links

## Boundaries and mapping

For REQ-AGENTS-CHAT-ARTIFACT-LINKS-001, Agents owns reply guidance and
safe consumption of the resulting Markdown. Reuse the
[task link context](../../tasks/system-design/chat-file-link-context.md) and
[native output contract](../../../decisions/2026-08-14-kandev-native-agent-rich-output.md).
The [workspace context decision](../../../decisions/2026-11-05-chat-file-link-workspace-context.md)
governs relative paths.

## Generation and opening (001.1, 001.2)

Keep the task prompt's richOutputSection compact. Pair FilePreview guidance
with an example such as `[View image](./preview.png)` for a file created in
the session checkout. Advise against copying to /mnt/data for sandbox URLs.
Keep package selection and prompt size limits intact.

TaskMarkdownFileLinkProvider supplies the mounted session context.
MarkdownFileAnchor passes a supported path through resolveMarkdownFileTarget
and the existing openFile callback. Use the existing desktop file panel and
phone MobileFileViewerPanel. Preserve their image sizing, available zoom,
back navigation, error handling and permissions. Keep the existing error
presentation when a supported path cannot be opened; a failed image read
reports an error without opening a viewer. Never bind a cached Markdown tree
to the session that first rendered it.

## Rejected targets and compatibility (001.3, 001.4)

Keep react-markdown's default URL transform for browser destinations. In the shared MarkdownLink
dispatch, before choosing a provider or fallback anchor, render children alone
for a missing, empty or whitespace-only href. Keep hook order stable. Preserve
child formatting and independent image actions. Leave existing blocked file
targets and valid links on their current paths. Apply the same rule to
streaming, cached and replayed messages without altering stored content.

A stripped URL carries no trusted file identity. Preserve the default denial
unless the original reference meets the publication rules below.

## Publication and ownership (002.1, 002.4)

Use the existing [rich output](agent-rich-output.md) publication and message
lifetime. Extend FilePreview with optional sandboxUri in the source catalog,
regenerate discovery and validate in both runtimes. Keep path mandatory.
The field declares an alias only. It cannot change which file the card reads.
For example a publisher can bind sandbox:/mnt/data/ux3656/repos-v2.png to
.kandev/ux3656/repos-v2.png. Prefer ordinary relative links in guidance.
Describe the optional field for agents that also issue export URLs.

Derive the default name by prefixing the full normalized preview path with
sandbox:/mnt/data/ and encoding each segment. Preserve .kandev and every
directory. An explicit name replaces the default. Accept only this literal
prefix and nonempty UTF-8 segments with one canonical percent encoding.
Reject dot segments, separators within decoded segments, backslashes, controls,
double encoding, malformed escapes, query, fragment and overlong names
(4096 bytes). Compare case sensitively. No host lookup or basename search.

Use persisted successful built-in tool input as the record. Restrict to
validated reachable FilePreview nodes in earlier completed calls in the
same session and turn as the assistant message. Require native tool identity
and success, never parse quoted text or user metadata as a publication.
Use durable message ordering, fail closed on uncertain ordering. Collapse
identical targets and reject conflicts across path or repository. Bind repo
through the card's existing source context and require an unambiguous root.
Capture the reference automatically. The workspace holds the bytes and
subsequent opens show current content just like the card. No new blob store,
shared mount, transcript migration or cleanup job. Old previews qualify for
the full-path rule only. A shorter historical alias cannot be reconstructed.

## Rendering and replay (002.2, 002.3)

Provide a turn-local map through assistant message context. Build once per
complete turn window using existing session message state and rich output
normalization. When boundaries are missing, hydrate through the existing
authorized message window around the turn, coalescing requests for visible
references. Keep unresolved on incomplete history, gaps or load failure.
Recompute on completion, history merge or session switch. Discard stale
responses and clear on unmount. Never cache resolved targets by text alone.

In task Markdown capture sandbox destinations on parsed link and image
nodes before defaultUrlTransform. Keep the candidate in internal node data
only, clear the browser destination and never spread it into DOM props.
Only MarkdownLink and MarkdownImage under assistant context may look up
that candidate. Feed a match through the existing repository-aware workspace
target and permission checks, then openFile or useMarkdownImage. Do not
reinterpret a card path against a different checkout. Retain the default
transform for every other scheme and preserve independent linked images.

For a missing or blank image source without a match, reuse the localized
unavailable status with alt text, keeping hook order stable. Render rejected
anchors as children only. Pending history can use the existing loading state.
A failed workspace read never retries against another path.
