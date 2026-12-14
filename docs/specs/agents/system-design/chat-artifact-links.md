---
status: current
system: agents
requirements:
  - REQ-AGENTS-CHAT-ARTIFACT-LINKS-001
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

Keep react-markdown's default URL transform. In the shared MarkdownLink
dispatch, before choosing a provider or fallback anchor, render children alone
for a missing, empty or whitespace-only href. Keep hook order stable. Preserve
child formatting and independent image actions. Leave existing blocked file
targets and valid links on their current paths. Apply the same rule to
streaming, cached and replayed messages without altering stored content.

A stripped URL carries no trusted file identity. A sandbox export may live
outside the session or no longer exist. Do not recover raw protocols, map
/mnt/data to the host, search for a basename or infer a preceding card.
An existing FilePreview remains independently actionable. No new API,
storage, telemetry or file probes are needed.
