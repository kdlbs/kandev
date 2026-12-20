---
status: draft
system: ui
created: 2026-12-19
owners:
  - kandev
---

# Compact chat activity requirements

## Overview

Task Chat and Quick Chat readers should see the agent's latest explanation while it works. UI owns how these transcripts present and disclose activity on desktop and phone. Provider and session owners determine what ran and how it ended.

## Requirements

### REQ-UI-COMPACT-ACTIVITY-001: Live activity and inspection

**Intent:** Make routine work easy to scan and individual operations easy to inspect.

#### Acceptance criteria

- **AC-UI-COMPACT-ACTIVITY-001.1:** From the first foreground tool, each consecutive run in a turn shall occupy one collapsed line. Update its count, short readable action and running indicator in place. Prefer the latest running call over late updates to older calls. Never preview raw multiline arguments or output. Keep agent prose, user messages, questions and rich results visible in chronological order and start fresh after each boundary. Count calls once, excluding Thinking.
- **AC-UI-COMPACT-ACTIVITY-001.2:** Each identifiable background tool and subagent shall occupy its own initially closed entry in launch order, even with identical titles or out-of-order results. Show the agent identity and latest known child activity, retain [subagent details](subagent-observability.md), and keep child calls under their owner. Missing background evidence shall never create speculative jobs. Use a neutral action when a title is unavailable.
- **AC-UI-COMPACT-ACTIVITY-001.3:** Opening a row shall show compact chronological history or that job's details. Open a specific operation for full command, diff or result, then retained output on demand. New events, completion and same-session reconciliation shall respect independent manual choices for surviving entries. Contentless rows shall expose no empty toggle. A failed output load shall allow retry without losing the history.
- **AC-UI-COMPACT-ACTIVITY-001.4:** Pending permissions and questions shall remain actionable once, outside closed details, including nested work. Settlement shall remove the pending control. A settled row shall stop spinning and show a concise summary using available counts and duration. Failure and cancellation shall remain distinguishable without opening the row, even after later success. Never infer success from missing results. Keep the final reply separate.
- **AC-UI-COMPACT-ACTIVITY-001.5:** Keyboard and touch users shall reach the same details. Provide localized names and status, expanded state, visible focus and a whole-row target at least 44 CSS pixels high on phone or coarse pointers. Keep status reachable with long labels and no page-level horizontal overflow.

### REQ-UI-COMPACT-ACTIVITY-002: Reading position during activity

**Intent:** Apply [transcript auto-scroll](transcript-auto-scroll.md) and [chat motion](chat-motion.md) to every disclosure level. A stable position means at most one CSS pixel of displacement on every painted frame while reachable, in a stationary viewport without competing navigation or reader movement.

#### Acceptance criteria

- **AC-UI-COMPACT-ACTIVITY-002.1:** With following enabled at latest, sending, row updates, parallel starts, approval changes, delayed layout, composer or keyboard resize and completion shall keep the newest content and running footer visible after bounded settlement. Identical-height updates shall cause no drift. A deliberate upward gesture, even a small one, shall interrupt catch-up immediately.
- **AC-UI-COMPACT-ACTIVITY-002.2:** Opening or closing a group, subagent, operation, repeated run or output shall hold the activated header stable. When the change leaves newer content below the viewport, pause following through further updates. If collapse shortens the range, clamp to its nearest valid edge. A toggle that still fits at latest shall leave enabled following ready for the next update.
- **AC-UI-COMPACT-ACTIVITY-002.3:** While paused, keep the same surviving visible line stable through changes above or below it, including delayed results, history prepend and activity settlement. Scrolling inside output shall preserve outer intent until the transcript itself scrolls. Returning to the bottom or Jump to latest shall resume subsequent following only when enabled. With auto-scroll off preserve the saved offset on append even from bottom and after a one-time jump. Inspection shall never change the preference.
- **AC-UI-COMPACT-ACTIVITY-002.4:** On resize keep the reading target visible where possible. After hiding, switching or restoring a session, honor that session's own follow, saved position, unread and explicit navigation rules. A target hidden inside a group shall lead to its owning disclosure. Refresh, reconnect, removed targets and late output shall never move a different session or override newer user navigation.

## Out of scope

No new preference, permanent disclosure history, provider lifecycle inference, permission authority, coordinator copilot redesign or change to standalone Thinking semantics.
