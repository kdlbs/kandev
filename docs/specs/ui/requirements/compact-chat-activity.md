---
status: active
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
- **AC-UI-COMPACT-ACTIVITY-001.2:** Each identifiable background tool and subagent shall occupy its own initially closed entry in launch order, even with identical titles or out-of-order results. Show the agent identity and latest known child activity, open [agent details](../../agents/requirements/subagent-navigation.md) separately instead of expanding a subagent in place, and keep child calls under their owner. Missing background evidence shall never create speculative jobs. Use a neutral action when a title is unavailable.
- **AC-UI-COMPACT-ACTIVITY-001.3:** Opening a row shall show compact chronological history or that job's details. Open a specific operation for full command, diff or result, then retained output on demand. New events, completion and same-session reconciliation shall respect independent manual choices for surviving entries. Contentless rows shall expose no empty toggle. A failed output load shall allow retry without losing the history.
- **AC-UI-COMPACT-ACTIVITY-001.4:** Pending permissions and questions shall remain actionable once, outside closed details, including nested work. Settlement shall remove the pending control. A settled row shall stop spinning and show a concise summary using available counts and duration. Failure and cancellation shall remain distinguishable without opening the row, even after later success. Never infer success from missing results. Keep the final reply separate.
- **AC-UI-COMPACT-ACTIVITY-001.5:** Keyboard and touch users shall reach the same details. Provide localized names and status, expanded state, visible focus and a whole-row target at least 44 CSS pixels high on phone or coarse pointers. Keep status reachable with long labels and no page-level horizontal overflow.

### REQ-UI-COMPACT-ACTIVITY-002: Reading position during activity

**Intent:** Apply [transcript auto-scroll](transcript-auto-scroll.md) and [chat motion](chat-motion.md) to every disclosure level. A stable position means at most one CSS pixel of displacement on every painted frame while reachable, in a stationary viewport without competing navigation or reader movement.

#### Acceptance criteria

- **AC-UI-COMPACT-ACTIVITY-002.1:** With following enabled at latest, sending, row updates, parallel starts, approval changes, delayed layout, composer or keyboard resize and completion shall keep the newest content and running footer visible after bounded settlement. Identical-height updates shall cause no drift. A deliberate upward gesture, even a small one, shall interrupt catch-up immediately.
- **AC-UI-COMPACT-ACTIVITY-002.2:** Opening a foreground activity group shall scroll the transcript down just enough to reveal its last entry above the composer. Show the whole group when it fits. If taller than the usable viewport, prioritize its bottom. Stay still if already visible. Target the opened group even in older history, never jump past it to newer messages. This one-time reveal shall respect user interruption and leave the auto-scroll preference unchanged. Closing a group or toggling a subagent, operation, repeated run or output shall hold the activated header stable. When the change leaves newer content below the viewport, pause following through further updates. If collapse shortens the range, clamp to its nearest valid edge. A toggle that still fits at latest shall leave enabled following ready for the next update.
- **AC-UI-COMPACT-ACTIVITY-002.3:** While paused, keep the same surviving visible line stable through changes above or below it, including delayed results, history prepend and activity settlement. Scrolling inside output shall preserve outer intent until the transcript itself scrolls. Returning to the bottom or Jump to latest shall resume subsequent following only when enabled. With auto-scroll off preserve the saved offset on append even from bottom and after a one-time jump. Inspection shall never change the preference.
- **AC-UI-COMPACT-ACTIVITY-002.4:** On resize keep the reading target visible where possible. After hiding, switching or restoring a session, honor that session's own follow, saved position, unread and explicit navigation rules. A target hidden inside a group shall lead to its owning disclosure. Refresh, reconnect, removed targets and late output shall never move a different session or override newer user navigation.

### REQ-UI-COMPACT-ACTIVITY-003: Current work and attributable outcomes

**Intent:** A reader can tell what the agent is doing now, what failed earlier and which command to inspect without guessing from a stale label.

#### Acceptance criteria

- **AC-UI-COMPACT-ACTIVITY-003.1:** Task Chat and Quick Chat shall count and display one operation for a verified terminal and execution pair, in either arrival order and after replay. Keep the command, outcome and accessible output together. Independent calls with identical text, standalone terminals and ambiguous pairs shall remain individually accessible. Count neither reasoning chunks nor internal activity without an exposed call.
- **AC-UI-COMPACT-ACTIVITY-003.2:** While the turn runs, the collapsed or expanded header shall show a fixed running indicator and the current foreground action. Show the newest visible Thinking summary when it follows completed tools, then replace it with the next tool and safe detail. Preserve the tool count through Thinking updates. Prefer a still-running call when evidence overlaps. A late result shall never displace a newer live action.
- **AC-UI-COMPACT-ACTIVITY-003.3:** Once an action ends, stop labeling it as running. While the foreground turn runs, show its live status and elapsed time when known once. Prefer the latest running foreground group in the active turn, even when later prose follows it; while that group shows current work, suppress the separate Working row. Otherwise, when the transcript tail is the active foreground group, show its current action or Working between actions without a separate Working row. If neither applies, show a separate Working row, including when the provider exposes no new detail. A call starting or ending shall not duplicate the live cue; within an owning group, update the header without adding or removing a row or restarting elapsed time. Announce status changes in a polite live region separate from the disclosure control, keep that control's accessible name stable, and expose elapsed time as a timer without announcing every tick. During streamed Thinking, announce the stable Working status instead of repeating changing summary text. After newer prose leave old completed groups summarized. Keep the agent's waiting, approval and interrupted states distinct. After settlement, reload or session change show only activity supported by that session and turn.
- **AC-UI-COMPACT-ACTIVITY-003.4:** Keep the group header free of failure counts. Expanding one level shall identify every failed operation by an icon and accessible status, with the exit code when known, including repeated commands. Keep successful commands muted, successful edits successful and cancellations separate. Later success shall preserve prior failures. Updates to one call shall never multiply its failures.
- **AC-UI-COMPACT-ACTIVITY-003.5:** On desktop and phone, keep the operation count, running indicator, and cancellation status visible while truncating long details. Preserve full accessible labels, focus, manual disclosure state and reading position through passive updates. Honor reduced motion and provide equivalent keyboard and touch inspection without hover. Keep output lazy and avoid repeated announcements for streamed text.
- **AC-UI-COMPACT-ACTIVITY-003.6:** In the separate active context compaction row, the grid spinner shall be vertically centered with the status label within one CSS pixel on desktop and phone, including reduced motion. Keep metadata, disclosure and settled status icons intact.

### REQ-UI-COMPACT-ACTIVITY-004: Scannable activity rows

**Intent:** Follow the current action without opening a group or losing the place in the conversation.

#### Acceptance criteria

- **AC-UI-COMPACT-ACTIVITY-004.1:** In native Task Chat and Quick Chat, a streaming foreground group starts closed and stays closed until opened by the reader. Both open and closed headers update one line in place with a stable count, a subtle running indicator, a localized action and the latest safe detail in muted monospace. Examples include a filename, a search term or a concise command. At the active tail between calls, keep the count and indicator and show Working instead of the completed action, without a false running claim. Newer live work takes precedence over late results. Preserve manual choices through updates.
- **AC-UI-COMPACT-ACTIVITY-004.2:** When a run ends, summarize known operations by kind, such as “Read 4 files” or “Ran 3 commands”. Count mixed operations accurately with a generic fallback. Keep prose boundaries, cancellations and errors visible. Use muted semantic icons, regular chat typography and one count per summary. Inside an expanded group show a thin guide, file-type icons with filenames and compact command titles with secondary arguments. Retain file actions, full output, diffs, repeated runs and failure details.
- **AC-UI-COMPACT-ACTIVITY-004.3:** Expandable Thinking and activity rows exchange the leading icon for a right chevron on hover or keyboard focus and brighten the label without moving any text. Open rows show a down chevron. Preserve status cues while interacting. Show “Thought for” with a reliable duration when available, otherwise a localized thinking label. Touch has a visible disclosure cue and a full row target. No interaction is implied for empty content.
- **AC-UI-COMPACT-ACTIVITY-004.4:** In running and settled foreground headers for one or more operations, the visible leading icon or chevron shall share the label's vertical center within one CSS pixel on desktop and phone. Hover, keyboard focus, opening and closing shall preserve alignment.
- **AC-UI-COMPACT-ACTIVITY-004.5:** Settled foreground headers shall show known positive elapsed time in localized hours, minutes and seconds, starting at the largest nonzero unit. For example, 1737 seconds reads “28m 57s” and 3661 reads “1h 1m 1s” in English. Omit the separator and time for invalid, unavailable or nonpositive intervals. Show the duration when valid timing arrives. A live header shows the turn's elapsed time instead of the group's duration.
- **AC-UI-COMPACT-ACTIVITY-004.6:** In a live foreground header, elapsed time shall directly follow the action and its detail at the left of the row, on desktop and phone. Long text shall truncate before it, leaving the time fully visible. The full row shall remain the disclosure target.

### REQ-UI-COMPACT-ACTIVITY-005: Completed turn summary

**Intent:** Read the final answer first and reopen the chronological work behind it.

#### Acceptance criteria

- **AC-UI-COMPACT-ACTIVITY-005.1:** Once a successful turn has a clear final answer and preceding work, fold intermediate progress prose, Thinking and routine activity under one “Worked for” disclosure with the known duration before the answer. Use a neutral activity label if timing is unavailable. Leave the user prompt, final response and its actions visible exactly once. Reopening shows the original order and nested disclosures. Omit the summary for direct answers with no work.
- **AC-UI-COMPACT-ACTIVITY-005.2:** Never fold active, interrupted, incomplete or ambiguous turns, or hide unresolved requests, failures, independent running work, user messages or rich results. Preserve manual inspection across completion. A reader inspecting earlier activity retains their place. Keep the final reply reachable when following, and reveal the owner for a navigation target inside collapsed history. Replay and session switching never transfer state between turns or sessions. Preserve keyboard, touch and reduced-motion behavior.

## Out of scope

No new preference, permanent disclosure history, provider lifecycle inference, permission authority, coordinator copilot redesign or change to the content or provenance of Thinking.
