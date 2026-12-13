---
id: "01-history-latency"
title: "Reduce time to current history"
status: done
wave: 1
depends_on: []
plan: plan.md
requirements:
  - REQ-UI-TASK-NAVIGATION-RESPONSIVENESS-001
acceptance_criteria:
  - AC-UI-TASK-NAVIGATION-RESPONSIVENESS-001.20
system_design:
  - ../../specs/ui/system-design/cached-task-reopen.md
---

# Reduce time to current history

Extend the existing desktop task-switch efficiency fixture. Use a long cached conversation for two workloads. For the reproduction probe, open A, switch to B, add 150 distinct tool rows and a final marker to A, then return. For the repeatable Markdown benchmark, append 105 distinct agent text messages and a marker per switch. Repeat once with live mock-agent output while away. Record input event to subscription, acknowledgement to history request, reply to store reconciliation and next visible frame. Use at least ten warm samples before and after on the same build configuration. Keep forced delays out of the latency comparison.

Inspect `apps/web/hooks/domains/session/use-session-messages.ts` and its subscription owner. Start the shared read at the earliest authorized session-entry point if profiling shows avoidable scheduling delay. If another stage dominates, record its stack and fix the measured work there. Require a lower median time to visible current content on the affected fixture, with no increase in latest-window request count or stale writes on a rapid A/B/A return. Preserve the readiness fence. Report the tail samples and remaining uncertainty.

## Verification

From `apps/web` run `pnpm e2e:run --host --shards 1 --project chromium tests/task/task-switch-efficiency.spec.ts`.

The Playwright command verifies the refresh behavior. For the manual benchmark,
use matching production-like E2E builds of the parent and fixed revision.
Seed A with 150 agent text messages and open it. For each of ten samples,
select B, wait for its chat to settle, and append 105 agent text messages and
a unique marker to A with the E2E API client. On the click back to A, record
`performance.now()`. Sample on animation frames until the current chat DOM
contains the marker. Correlate `session.subscribe` and `message.list` by their
WebSocket request IDs. Use one extra switch with a mock-agent reply sent to A
while B is active. Alternate the tasks without reloading the browser.

## Results

A Chromium CPU profile showed repeat Markdown parsing while the cached transcript
remounted. A WebSocket proxy sample received the latest-window reply 62 ms after
forwarding the request, while the browser took longer to apply the reply. Agent
replies now use the existing bounded static Markdown cache with their own
renderer configuration. The session-entry request still follows subscription
readiness.

Ten unthrottled warm switches with 105 appended agent text messages per switch measured
1,201 ms before and 601 ms after at the median, from click to the first animation
frame with the updated message in the DOM. The observed ranges were
1,032–1,486 ms and 531–706 ms. Each switch sent one latest-window request.
One extra sample with real mock-agent output while away measured 1,059 ms before
and 526 ms after. The original multi-second delay was reproduced only with a
deliberately delayed reply.

Focused Markdown tests verify cache reuse, renderer isolation, and eviction.
