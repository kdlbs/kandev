---
created: 2026-12-27
status: implemented
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-004
  - REQ-AGENTS-SUBAGENT-LIFECYCLE-006
system_design:
  - ../../specs/agents/system-design/background-work.md
  - ../../specs/agents/system-design/subagent-provider-lifecycle.md
legacy_specs: []
---

# Show OpenCode subagent output in Background Work

## Overview

[Issue #6163](https://github.com/kdlbs/kandev/issues/6163) reports that a
running OpenCode subagent opens in Background Work with only its title, its
status and "Output is not available for this job". Order 01 streams the child's
text into the existing viewer. Order 02 adds the child's tool activity to the
same detail. Order 01 is useful alone, so it goes first.

### Root cause

This violates active criteria AC-AGENTS-BACKGROUND-WORK-004.1 and .3. No
requirement changes. The cause was confirmed by a read-only code trace:

1. `openCodeChildCardEventLocked` in `opencode_child.go` puts
   `InspectionOnlyWorkloadCapabilities()` on the card and the observation. That
   sets output to `none`, so `hasReadableOutput` selects the unavailable copy.
2. `processOpenCodeChildUpdateLocked` receives assistant text but only
   accumulates it in `child.resultText`. That reaches the chat card with the
   terminal event. No `WorkloadOutputChunk` is ever sent.
3. Child tool calls are saved as messages with `parent_tool_call_id`. The
   desktop and phone details never read them.

Changing only the capability would replace one empty message with another.

## Scope

### In scope

- Live and retained assistant text for OpenCode child jobs.
- Child tool activity in desktop and phone job details.

### Out of scope

- Stop, interrupt or input controls for OpenCode children.
- Reasoning, usage, schema, endpoint or wire-protocol changes.
- Transcript declarations for other providers.
- Text of children that ran before this change. Their stored rows keep
  output `none`.
- Publication is deferred to the assigned PR step.

## Technical approach

- **Adapter:** declare the real capabilities and send buffered text through
  `EventTypeBackgroundWorkOutput`. Lifecycle, orchestrator, task storage,
  WebSocket and browser store already carry these events for Claude shells.
  Retain an explicit truncation marker if appending a chunk fails or its offset
  exposes a missing range. Flush a short buffered line on adapter close.
- **Viewer:** read paged history into the detail and render child messages with
  the existing parent index and `MessageRenderer`, gated by
  `capabilities.transcript`. Keep Activity page reads out of shared chat
  history. Retry failed session registration before reading. Replace the local
  newest page and clear cached live updates after a delivery gap; keep older
  page loading available while retained history remains.

Writing tool names into the text stream would need only the adapter. It was
rejected because AC-AGENTS-BACKGROUND-WORK-004.3 requires the normalized
transcript representation, and it would duplicate the transcript.

| Provider                         | Evidence                    | Behavior                       | Check                        |
| -------------------------------- | --------------------------- | ------------------------------ | ---------------------------- |
| OpenCode ACP with child updates  | Validated child envelope    | Text stream and tool activity  | Adapter tests, both journeys |
| Older OpenCode ACP               | No child envelope           | Unchanged, no child job        | `TestOpenCodeChildIsolation` |
| OpenCode shells, Cursor, Copilot | Inspection-only declaration | Unchanged                      | Existing package tests       |
| Claude shells, OMP, Codex        | Own output declaration      | Unchanged, no Activity section | Panel component test         |

## ASCII UI preview

**UI-01. Running child, desktop detail tab.** The Activity section, text output
and single scroll owner are required. Tool wording is illustrative.

```text
Before
+--------------------------------------------------+
| Subagent  Running   Read only                    |
| Check                                            |
| Output is not available for this job             |
+--------------------------------------------------+

After
+--------------------------------------------------+
| Subagent  Running   Read only                    |
| [Search output]  Auto-scroll on  Clear           |
|--------------------------------------------------|
| Check                                            |
| Activity                                         |
|   > Read file a.txt                      done    |
|   > Run tests                            running |
| The parser accepts empty input.                  |
| Checking the callers next.                       |
+--------------------------------------------------+
```

**UI-02. Running child, phone detail.** Same order in one full-height scroll.
Back and Close keep their 44px targets.

```text
+----------------------------+
| Back   Check            X  |
| Running  Subagent          |
|----------------------------|
| Check                      |
| Activity                   |
|  > Read file a.txt    done |
|  > Run tests       running |
| The parser accepts empty   |
| input.                     |
+----------------------------+
```

**UI-03. Source card outside loaded history, both layouts.**

```text
| Activity                   |
| [ Load older messages ]    |
| <retained text output>     |
```

## Tests

| Criterion                          | Evidence                                                                                                                                                                            |
| ---------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| AC-AGENTS-BACKGROUND-WORK-004.1    | `opencode_child_output_test.go`: `TestOpenCodeChildOutputStreams`, `TestOpenCodeChildOutputBoundaries`; `opencode_child_output_delivery_test.go`: `TestOpenCodeChildOutputDelivery` |
| AC-AGENTS-BACKGROUND-WORK-004.3    | `workload-activity.test.tsx`; both panel journeys                                                                                                                                   |
| AC-AGENTS-SUBAGENT-LIFECYCLE-006.2 | `TestOpenCodeChildOutputDelivery`; existing `TestOpenCodeChildWire`; both journeys                                                                                                  |

`TestOpenCodeChildOutputStreams` fails before the correction because the job
declares output `none` and sends no chunk.

## E2E tests

Extend the existing nested-child journeys instead of adding new ones:

- `tests/task/opencode-background-work.spec.ts` on `chromium`.
- `tests/task/mobile-opencode-background-work.spec.ts` on `mobile-chrome`.

Each opens the running Check job, sees late text and tool activity, then sees
both again after settlement and reload. The mock fixture sends the late text.

## Work orders

- [x] [Task 01: Stream child text into its job](task-01-stream-child-text.md)
- [x] [Task 02: Show child tool activity in job details](task-02-child-activity.md)

## Verification results

The final fixup candidate passed the changed-package Go tests and lint, 14 focused web test files (215 tests), typecheck, and Oxlint. Managed Playwright runs passed three desktop and two phone tests with the simulated OpenCode provider. Specification lint and documentation validation passed after the design and work-order updates. Task 02 records the current working-tree digest and final desktop and phone runs.

## Risks

- Chunks rewrite the retained job row. Buffering limits the write count.
- A short unfinished line waits for a buffer boundary or adapter close.
- The simulated provider proves the checked frame shapes. It does not prove
  the reporter's Kubernetes deployment.
