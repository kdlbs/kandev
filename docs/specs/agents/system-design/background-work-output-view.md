---
status: current
system: agents
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-004
  - REQ-AGENTS-BACKGROUND-OUTPUT-001
---

# Background Work Output View System Design

## Ownership

This document covers how the browser retains and displays job output. The
[background work design](background-work.md#content-and-accounting) owns delivery,
persistence and accounting.

## Retained window and Clear

For AC-AGENTS-BACKGROUND-WORK-004.5, the existing browser store appends
`WorkloadOutputChunk.chunk` to the retained string and keeps its last 200 \* 1024
JavaScript UTF-16 code units. On each append it copies `chunk.offset` into
`output_offset`; it does not derive a retained-window start from that value.
The backend merge uses Go string byte lengths and its offset is not a JavaScript
index. Do not subtract transport offsets from string lengths.

The session runtime store owns a client-only sidecar per retained session and
workload: its run identity, an output-generation token, and the number of JS
code units evicted since that generation began. A store-local scalar allocates
fresh generation tokens, including after removal and re-addition; no token or
sidecar is a public DTO, wire field, or persisted schema. Each view separately
owns its clear anchor `(session, work, run, generation, end)`. Clear captures
`end = evicted + output.length`; render slices at
`clamp(end - evicted, 0, output.length)` while the anchor identity and generation
match. A missing or mismatched anchor displays the current retained output.
Repeated Clear replaces the anchor. No cleared history is retained.

On a real append, add `max(0, oldOutput.length + chunk.length - cap)` to the
sidecar's evicted count in the same store update as the existing output slice.
An accepted list snapshot with identical resulting output and run, or an accepted
lifecycle update omitting output, preserves the generation and count; a rejected
update changes neither. If an accepted independent snapshot or update actually
replaces output with a different string, create a fresh generation with eviction
count zero. The old view anchor no longer applies, so that replacement is shown
as the current retained output; no content-overlap inference attempts to identify
post-clear text. A changed run also starts a fresh generation. Selecting another
session or workload cannot reuse an anchor. Removing a workload from a list,
clearing background work, or purging its session removes its sidecar; re-addition
gets a fresh generation. A view's Clear does not mutate shared output or another
view's anchor. This specifies the current accepted store transitions, not stale
snapshot ordering or a new reconciliation contract.

The count and token are bounded scalar metadata per retained workload, with no
historical string copy. Keep the existing cap, truncation indication, transport,
and persisted history. Search filters the post-clear view and auto-scroll uses
that view. The store subscription, anchor, and visible-output selection belong
in `hooks/domains/session/use-cleared-background-output.ts`; the detail component
uses that hook. Phone inspection renders raw output without a clear control.

## Paused output

For AC-AGENTS-BACKGROUND-WORK-004.6, the same hook holds a view-local copy of
the post-clear output while auto-scroll is off. The copy records its run
identity, generation, start position (`evicted + clear cut`) and truncation
flag. Within one generation, append the live text after the copy's absolute
end. In a new generation, append only if the replacement starts with the exact
held text; do not search for partial overlap. If neither applies, or the copy
reaches 1 MiB (1024 \* 1024 code units), keep it unchanged and show a localized
notice below the output. Until resume, this takes precedence over showing a
replacement as described above. An empty copy, another run or another workload starts
again from the live view. Clear also discards the copy. Resuming drops it and
returns to the live view. Search filters the copy. The truncation notice uses
the copy's flag, so eviction during a pause cannot insert a line above the text.
The store window, transport and phone inspection are unchanged.

## Following output

For REQ-AGENTS-BACKGROUND-OUTPUT-001, scroll the end of the output into view
instantly on each change of the displayed text. A smooth scroll falls behind
steady output and leaves an animation to cancel on pause. The first render does
not scroll, so the command and status stay visible when the view opens.

Dockview keeps inactive panels mounted without a size, so a scroll there has no
effect. If the scroller has no height when output changes, record that output was
missed. A `ResizeObserver` on the scroller scrolls once when it has a height
again, then clears the record. Returning without missed output does not scroll.
Turning auto-scroll off disconnects the observer and clears the record.
The hook lives beside the detail component in `use-output-following.ts`.

## Implementation packages

- [Clear-window repair](../../../plans/background-work-clear-window/plan.md)
- [Paused-output repair](../../../plans/paused-job-output/plan.md)
- [Output-following repair](../../../plans/background-output-following/plan.md)
