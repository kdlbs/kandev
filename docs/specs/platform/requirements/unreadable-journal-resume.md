---
status: draft
system: platform
created: 2026-12-29
owners:
  - kandev
---

# Resuming a session whose delivery journal cannot be read

## Overview

agentctl keeps a delivery journal so that agent output survives a restart.
When that file is damaged, the session cannot accept work, even though the
agent can still load the conversation. The saved conversation is the source of
truth. This extends [durable delivery](durable-agent-delivery.md).

## Terminology

An **unreadable journal** is one that agentctl rejects as damaged or missing
from retained storage. A locked, full, permission-denied or newer-format
journal is not unreadable: its data may be intact and the cause can be fixed.

## Requirements

### REQ-PLATFORM-UNREADABLE-JOURNAL-001: Resume with an unreadable journal

**Intent:** A damaged bookkeeping file must not end a conversation, and
recovery must not repeat or invent work.

#### Acceptance criteria

- **AC-PLATFORM-UNREADABLE-JOURNAL-001.1:** When the user selects Resume for a session whose journal is unreadable and no owner of the session is confirmed alive, the system shall restore the original native conversation and accept the next user message once.
- **AC-PLATFORM-UNREADABLE-JOURNAL-001.2:** Automatic opening, automatic startup retry and backend restart shall not set a journal aside.
- **AC-PLATFORM-UNREADABLE-JOURNAL-001.3:** The system shall keep the damaged file until the session is deleted. It shall never delete or rewrite it during recovery.
- **AC-PLATFORM-UNREADABLE-JOURNAL-001.4:** No instruction shall be sent again. An instruction without a proven outcome shall show as interrupted with an unknown outcome, and queued instructions shall stay queued until the user releases them.
- **AC-PLATFORM-UNREADABLE-JOURNAL-001.5:** After recovery, the conversation shall show one notice that some agent output may be missing. The notice shall survive reload on desktop and phone.
- **AC-PLATFORM-UNREADABLE-JOURNAL-001.6:** When recovery is interrupted at any step, the next Resume shall finish it without a second damaged copy, a second notice or a lost message.
- **AC-PLATFORM-UNREADABLE-JOURNAL-001.7:** When the journal is locked, full, permission-denied or newer than this version, or when the peer cannot set a journal aside, the system shall keep the current block and explain the cause.

## Out of scope

Repairing or reading records from the damaged file, automatic recovery without
a user action, and starting a new conversation when the native one is missing.

## References

[System design](../system-design/unreadable-journal-resume.md) and
[implementation plan](../../../plans/unreadable-journal-resume/plan.md).
