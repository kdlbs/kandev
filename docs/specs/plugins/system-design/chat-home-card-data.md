---
status: draft
system: plugins
requirements:
  - REQ-PLUGINS-CARDDATA-001
  - REQ-PLUGINS-CARDDATA-002
  - REQ-PLUGINS-CARDDATA-003
owners:
  - kandev
---

# Chat access to saved card data

## Boundary

`CardStore` owns saved values and the one-level data inverse. Existing MCP execution identity, card ownership, workspace scope and principal-bound Quick Chat creation IDs authorize data tools. Task access also keeps principal-bound Quick Chat history private after a workspace is shared. Browser card state owns optimistic edits and the already-open card components.

## Journal and operations

Per-key `savedRevisions`, inverse and write-receipt fields are optional additions to the existing journal; there is no format-version bump. Missing revisions are zero and remain tracked after deletion. Read requires `Current` and returns source from that exact applied `CardVersion`, plus selection revision, Changed identity, digest and saved values/revisions. Values from a removed entry are not exposed.

The store accepts at most 32 saved keys per card and at most 256 KiB of
serialized JSON values in total. Keys use
`^[A-Za-z0-9._-]{1,64}$`. The byte limit counts the encoded values, not the
key strings.

Under the journal lock, browser and chat writes validate the current selection, Changed identity, digest, and absence of a pending replacement. Chat changes validate all keys before writing, enforce stable top-level JSON types, advance each touched key revision, and persist one inverse bound to the originating chat. Undo checks all produced revisions and that chat identity before restoring any key. Reusing an entry for another card clears its saved values, revisions, inverse and receipts.

The data read tool returns the scope values needed by the change tool. The change tool requires those values for both edits and undo, along with per-key revisions for edits. Browser writes carry the same card scope and a stable request ID; a bounded receipt makes an exact retry idempotent after a lost response or journal error. A card replacement pending trial blocks both write paths.

## Browser and live state

The saved-value hook keeps local state per key. A definite key-revision conflict can replay ordered functional updates, up to three attempts; plain strings retry as the newest typed value. A stale literal array or object is kept on screen with the normal error instead of replacing newer list data. Uncertain transport retries reuse the exact request ID and payload, never rerunning an update callback. Writes for a key stay serialized across flushes.

Successful writes publish the committed value through the existing card session. The hook chooses a newer current revision over a delayed response, applies deletion as absence, and ignores acknowledgements from a different card scope. The todo starter derives IDs from `previous.nextId` within functional updates and blocks actions on the optimistic row while its add is pending.

## Mapping

| Requirement | Design |
| --- | --- |
| REQ-PLUGINS-CARDDATA-001 | Boundary; Journal and operations |
| REQ-PLUGINS-CARDDATA-002 | Browser and live state |
| REQ-PLUGINS-CARDDATA-003 | Journal and operations |
