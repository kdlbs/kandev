---
status: current
system: plugins
requirements:
  - REQ-PLUGINS-COMPOSER-DRAFT-COMMANDS-001
---

# Composer draft commands design

## REQ-PLUGINS-COMPOSER-DRAFT-COMMANDS-001

`createPluginComposerCapability` in `apps/web/lib/plugins/composer-capability.ts`
owns the undo history. Each composer supplies native operations that insert a
line break, clear the draft, and capture a snapshot. A snapshot has a
comparison key and a restore function. The history records the snapshot before
each change and the key after it. Undo restores the snapshot only while the
live key still matches. The capability keeps the latest 100 changes.

The chat composer captures the editor document, so a restore keeps chips and
the caret. The creation composers capture plain text and the selection. Their
reference editor rebuilds saved-prompt chips from that text. All operations
read the live editor or the synchronous draft value, not the last render.

The key includes a revision that advances when the host replaces the draft,
for example after a native send. The hook also discards the history after a
render in which the draft no longer matches the latest change. The capability
is revoked with the composer identity, as described in
[Composer interruption](composer-interrupt.md).
