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

The private card journal owns saved values and data undo. The existing authoring MCP execution binding supplies the user, workspace and chat identity. The browser card host owns optimistic state, revision-aware writes and live rendering.

## Journal and operations

`CardStore` keeps `savedRevisions` beside each entry's existing `saved` map and one optional `dataUndo`. These additive fields have no journal-version bump; absent fields load as empty and revisions start at zero. A data inverse records each touched key's prior presence/value and the revision produced. Removal, ID reuse and a confirmed code-digest change clear it. Ordinary card Undo remains separate.

Read and change operations select an exact live card under the store lock. Read returns `{id,title,values:{key:{value,revision}},source}`. Removed keys with a retained revision appear with `value:null`, so a later write can use that revision. The live source is retained with the applied version; legacy cards can use their retained checked revision when available. Change validates one to eight distinct keys, expected revisions, non-null JSON types and the existing 32-key/32-KiB limits before persisting any value. Each successful key write increments its revision. Stale batches return current values and a read-again message without writing. Data undo verifies all recorded revisions first, then restores or deletes every prior key and increments those revisions; it consumes the inverse only after a successful journal save.

The MCP tools `read_home_card_data_kandev` and `change_home_card_data_kandev` use the same private execution authorization as card authoring. They add no permission or approval. `change` accepts either a changes array or `undo:true`. The authoring rollback handler checks whether the same chat's latest card change is data and, if so, refuses with the data-undo tool and arguments.

## Browser and live state

The card data HTTP write includes `baseRevision` and the live digest. On mismatch, the server returns the current value and revision. The host write queue keeps ordered functional updates and the latest literal value per key, rebases them on that response, and retries up to three times. This lets list operations compose while the latest Notes text wins. The card session publishes committed saved values and revisions through its existing state subscription, so open cards and pages update across tabs without remounting editors. A digest check and live-card check fence writes from removed or superseded modules.

## Mapping

| Requirement | Design |
| --- | --- |
| REQ-PLUGINS-CARDDATA-001 | Journal and operations |
| REQ-PLUGINS-CARDDATA-002 | Browser and live state |
| REQ-PLUGINS-CARDDATA-003 | Journal and operations |
