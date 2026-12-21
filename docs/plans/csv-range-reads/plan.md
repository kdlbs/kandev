---
created: 2026-12-20
status: implemented
requirements:
  - REQ-PLUGINS-FILE-VIEWERS-002
  - REQ-PLUGINS-CSV-VIEWER-001
system_design:
  - ../../specs/plugins/system-design/file-viewers.md
  - ../../specs/plugins/system-design/csv-file-viewer.md
legacy_specs: []
---

# Load CSV pages on demand

## Overview

Open the first page without downloading a large CSV. Extend the host in
[Kandev PR #6002](https://github.com/kdlbs/kandev/pull/6002). Use the new
contract in a separate [CSV plugin](https://github.com/kdlbs/kandev-plugin-csv-viewer)
PR from its current main. Preserve the completed [first version](../csv-file-viewer/plan.md)
and [whole-file viewer](../file-viewer-plugins/plan.md) results as historical evidence.

## Decisions

On 2026-12-20 the user requested lazy host reads and separate PRs.
The previous CSV package downloaded up to 64 MiB before parsing. This
changes AC-PLUGINS-CSV-VIEWER-001.6 and adds .7 through .9 and
AC-PLUGINS-FILE-VIEWERS-002.6 through .8. Repeat the access, parser,
paging and recovery checks in the orders below. Prior full-read smoke
tests cannot establish partial transfer. See the [decision](../../decisions/2026-12-20-file-viewer-range-reads.md).

The proposed 1 GiB source limit, 256 KiB range limit and 64 KiB initial
window are engineering choices for review. Exact totals require reading
all logical records. Defer totals until the user reaches the end.
An unseen page may require scanning everything between it and the
last known record. Avoid speculative reads after the requested page.

## Scope and technical approach

Use the [file viewer design](../../specs/plugins/system-design/file-viewers.md#on-demand-ranges)
for opt-in range registration and the existing permission checks. Bind
the range mode in the manifest, registry and both preview stores. Use
`usePluginFilePreview` to deliver the approved reader to the component.
Let the [CSV worker](../../specs/plugins/system-design/csv-file-viewer.md#parsing)
request data as needed. Keep CSV parsing outside the host. Do not change
the 10 MiB text limit, chat cards, STL rendering or external file policy.
No release, marketplace update, automatic merge or new storage.

| Consumer | Transport and identity | Expected result and proof |
| --- | --- | --- |
| Existing viewer | Single-use authenticated read | Existing 64 MiB and replay tests pass |
| Updated local executor | One selected descriptor and range token | Verify actual offsets, byte counts and stable revision |
| Remote executor | Same authenticated agentctl routes and execution identity | Test client framing and replacement with controlled servers. Run live transport qualification before release |
| Older executor or incompatible provider | Missing mode acknowledgement or registration mismatch | Reject without a legacy download or backend path fallback |

## ASCII UI preview

### UI-01 First page and navigation

Open Files, then select a large CSV. Small files keep the editor and
**Open with**. Illustrative content for AC-PLUGINS-CSV-VIEWER-001.7 and .8.

```text
Desktop file panel
orders.csv                                 [Open as text]
[x] First row is header
Item                   Quantity                 Price
Paper clips                  24                  1.50
Rows 1-25        Page [1   ] [Go]    [Previous] [Next]

Phone Files view
orders.csv       [Open as text]
[x] First row is header
Item            Quantity   ...
Paper clips           24
Rows 1-25
Page [1   ] [Go]
[Previous]              [Next]
```

Keep Previous disabled on the first page. The table owns both scroll axes.
The fixed footer wraps in the full-height phone panel above the safe area.
Use shared state, localized controls, visible keyboard focus, 28 px desktop
controls and at least 44 px touch targets. Keep controls reachable on narrow
fine-pointer layouts. Use the existing mobile file viewer as the exemplar.

### UI-02 Progress, totals and recovery

Same footer order on both layouts. The phone retains the three lines
above. Keep the current page during a jump. Use the existing host status
area for transfer failures. Cover AC-PLUGINS-CSV-VIEWER-001.8 and .9
and AC-PLUGINS-FILE-VIEWERS-002.7 and .8.

```text
Opening      Loading CSV preview
Seeking      Loading page 440
At end       Rows 10,976-11,000 of 11,000   Page [440] of 440
Past end     Enter a page from 1 to 440.
Read failed  Preview unavailable. [Retry preview]
Over limit   This file exceeds the 1 GiB preview limit.
```

Disable Next at the end. Use existing empty and malformed-file messages.
Examples show structure. The final strings follow each project's localization.

## Work orders

- [x] [Task 01 – Serve approved file ranges](task-01-host-ranges.md)
- [x] [Task 02 – Read CSV pages on demand](task-02-csv-pages.md)

Task 02 requires Task 01 for package validation and browser tests.
Use the current host PR head `0904f3926e44691f883127288c0fc8df915e0ee2`
as the implementation comparison base for this follow-up. Record exact
Git revisions and archive digest for both repositories. Keep the plugin
source in its attached sibling repository.

## Tests

- AC-PLUGINS-FILE-VIEWERS-002.6 to .8. Extend `TestFilePreviewExternalApprovalHTTP`,
  `TestFilePreviewPoolExpiryAndReplay`, `TestFilePreviewClientRequiresCompletion`
  and `TestFilePreviewExecutionReplacement`. Add section-read and registry
  checks in Task 01. Verify no file-sized read at either network hop.
- AC-PLUGINS-CSV-VIEWER-001.2 to .5 and .7 to .9. Extend the quoted records
  and superseded requests cases in plugin `tests/csv.test.js` and
  `tests/preview.test.js`. Compare exact page contents, ranges and cancellations.

## E2E tests

The host fixture in `apps/web/e2e/tests/plugins/file-viewer-flow.ts`
keeps whole-file coverage. Plugin `e2e/csv-viewer.case.ts` proves
AC-PLUGINS-CSV-VIEWER-001.1 through .9 on `chromium` and `mobile-chrome`.
Capture UI-01 and UI-02 and measure requested bytes before and after navigation.

## Risks

A partial HTTP response can resemble a valid shorter record. Verify exact
framing before parsing. Record delimiters can occur inside quoted fields.
A remote host may support only legacy reads. Never retry by fetching all bytes.

## Verification results

Focused Go tests, race checks, SDK checks and 77 web tests passed.
Desktop and mobile Chromium each read a 64 KiB payload for the first 25 rows
of the 13.2 MiB fixture. Both reached page 440 and verified changed-file
recovery. The existing whole-file viewer flows also passed. See the work
orders for evidence and the plugin revision.
