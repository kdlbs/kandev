# ADR-2026-12-14-outbound-machine-enrollment-identity: Shared link secret for enrollment, per-machine key for control

**Status:** proposed
**Date:** 2026-12-14
**Area:** backend

## Context

Issue #5892 lets machines without SSH or inbound access connect outbound to one
Kandev instance. Several machines must be able to enroll at the same time with
one hand-typable command and one secret. Machines that share a name and network
must stay independent, and each machine must be revocable on its own. A
temporary machine must lose access when its helper exits, and must leave nothing
reusable behind.

## Decision

Separate the right to request enrollment from the identity of the machine.

- An expiring enrollment link carries a public short code and a
  server-generated 80-bit shared secret. The server stores only a digest of the
  secret. The secret authorizes only the creation of a pending claim.
- Each helper run generates an Ed25519 key pair in memory. The public key and a
  claim ID are part of the claim. The public key is the machine's identity, and
  its fingerprint is what an administrator reviews.
- Status reads and the outbound control connection authenticate by signing a
  server challenge with the machine key. The link secret never authenticates a
  connection.
- The helper is the existing `agentctl` binary, run with a `connect`
  subcommand. The backend serves it from the published helper set with pinned
  SHA-256 digests.
- Approvals, denials, link closures, and claims serialize on the link row, so a
  closure that races an approval has exactly one committed outcome.

## Consequences

The secret can be shared with several machines without any machine being able
to act as another one. Losing the helper process loses the key, which ends a
temporary registration with no server-side cleanup. Persistent registration in
a later batch must store the key locally, which adds custody and rotation work.
The pairing endpoints and the control endpoint use separate credentials, so
batch 5 can host them at separate addresses. An attacker who learns the secret
can create pending entries until the link closes, but cannot gain access
without an administrator's approval of a fingerprint.

## Alternatives Considered

- Per-machine one-time codes: require ordering and coordination for every
  machine, which the issue rules out.
- Treat the link secret as the connection credential: one leak would affect
  every machine, and machines could not be revoked independently.
- A PAKE handshake for the secret: protects against a server impersonator, but
  needs custom crypto in a shell bootstrap. HTTPS or a private route already
  limits that risk.
- A separate helper binary: adds release, signing, and manifest work, and
  batch 2 needs `agentctl` on the machine anyway.
