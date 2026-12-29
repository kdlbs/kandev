---
status: draft
system: disambiguate-waiting
created: 2026-12-28
owners: [kandev]
---

# Waiting for an OpenCode command

An operator returning to a build needs to know whether to wait, answer a
question or check a result. The waiting projection owns this distinction.
A shell can outlive the foreground budget even when launched synchronously.

## Requirements

### REQ-DW-COMMAND-001: Verified command waits

- **AC-DW-COMMAND-001.1:** After either an explicit background launch or a
  foreground timeout, Kandev shall recognize the owning OpenCode shell from
  structured provider evidence. Only a verified live job with reliable
  completion and wake tracking qualifies. Unsupported providers, launch-only
  reports, conflicting identities and text alone shall retain existing behavior.
- **AC-DW-COMMAND-001.2:** While the foreground is idle with qualifying work,
  desktop and phone shall show the active count in the background jobs chip
  and elapsed time per job in its list. Show the last provider confirmation
  only for unconfirmed work. A command wait raises no human-input alert. Subscribed turn-finished notifications remain independent. A real question or permission request
  shall remain visible and actionable with its usual alert. New surfaces and
  diagnostics shall disclose no shell arguments, output, credentials or paths.
- **AC-DW-COMMAND-001.3:** Success, failure or cancellation shall settle each
  matching job once, including early, delayed or repeated callbacks. Remaining
  live jobs shall stay visible in the same list. After the last exit, the
  chip shall show the highest-priority outcome count and the list shall
  show results while waiting for OpenCode. After 60 seconds without
  resumption, its footer shall explain that the user can send a message
  to continue.
  A matching resume before or after expiry shall remove that guidance.
- **AC-DW-COMMAND-001.4:** On connection loss or server restart, the user
  shall see unconfirmed jobs in the same list with their last confirmation
  time when known. After 60 seconds from loss or first restart detection the
  footer shall tell the user to check those jobs before sending a message. Reload and duplicate events shall
  preserve settled outcomes and deadlines. Stale or reused identities shall
  never affect a successor or sibling.
- **AC-DW-COMMAND-001.5:** Workflow moves shall preserve unfinished shells,
  including lost status and its original deadline. A completed result shall
  follow its own turn's completion move. Other moves retire finished advice.
  Manual continuation clears the previous advice. Only a fresh native idle
  snapshot may restore the wait after that turn, even across step changes.
  Explicit stop, terminal session state and native reset retire the wait.
  Verified live work shall prevent idle suspension. A wait
  shall never issue a prompt, replay a command, advance a step or suppress
  a genuine question. Existing input and wakeup controls remain available.

## Out of scope

General notification deferral, changing subscribed turn-finished events,
new shell controls, and delivery of a complete automatic transcript.
