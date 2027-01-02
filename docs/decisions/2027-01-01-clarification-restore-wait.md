# ADR-2027-01-01-clarification-restore-wait: Wait for the restart restore before claiming an answer

**Status:** accepted
**Date:** 2027-01-01
**Area:** backend, frontend, protocol
**Amends:** [Bound clarification responses with indexed lookup](2026-09-05-bounded-clarification-response-path.md), specifically the 40-second web request deadline.

## Context

After a backend restart, Kandev accepts requests before it has reloaded the
conversations of interrupted agents. A recovery block rejects prompts until that
restore ends. An answer submitted in this window was claimed, rejected and
reopened, and the user received a generic HTTP 500.

## Decision

Wait for the existing restore job before the durable claim, for at most 20
seconds. Return HTTP 503 with `session_resuming` or `session_recovery_required`
when the session is still not ready.

Raise the web request deadline from 40 to 60 seconds. The server phases now
total 55 seconds, and a client must not give up while a claimed delivery can
still fail. Extend the connection write deadline for this endpoint to match.

## Consequences

- Most answers sent during the restore succeed on the first submission.
- The submitting state can last longer before an error is shown.
- A failed or slow restore never creates a claim, so the question stays pending.
- A longer restore needs a manual retry. The message says so.

## Alternatives Considered

1. **Wait after the claim.** Rejected. In an experiment a concurrent request
   reported the question as answered before delivery. A failed restore ended the
   session, the claim could not be reopened, and the answer was lost.
2. **Remove the block check for answers.** Rejected because the check prevents a
   prompt from racing an interrupted delivery whose outcome is unknown.
3. **Return a code at once and retry in the browser.** Rejected because each
   client would need its own retry loop, and plugin and MCP callers would still fail.
4. **Keep 40 seconds and wait for 5.** This needs no deadline change, but agents
   that take longer to reload would still show an error.
