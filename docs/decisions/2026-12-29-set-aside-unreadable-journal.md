# ADR-2026-12-29-set-aside-unreadable-journal: Set an unreadable delivery journal aside on explicit Resume

**Status:** accepted
**Date:** 2026-12-29
**Area:** backend, protocol

## Context

A damaged delivery journal blocks a session for good, although the provider can
still load the conversation. ADR-2026-12-02-acp-first-delivery-recovery already
treats delivery records as auxiliary when they are incomplete. It does not
cover a journal that cannot be opened.

## Decision

On explicit user Resume only, rename the damaged file, start a new journal with
a new delivery identity and load the same native session. Never delete the
file, never resend an instruction, hold queued instructions, and show that output may be missing. Apply
this only to damaged or missing files, not to locks, full disks, permissions or
newer formats.

## Consequences

Users regain their conversation without manual file work. Output that was only
in the damaged file is absent from Kandev's transcript. Damaged copies use disk
space until the session is deleted.

## Alternatives considered

- **Delete the journal:** destroys the only evidence of unprojected output.
- **Recover automatically:** hides data loss and acts after a restart.
- **Keep failing closed:** leaves a usable conversation unreachable.
- **Repair the file:** needs format-level forensics with no success guarantee.
