# ADR-2026-12-01-acp-inbound-byte-backpressure: Bound ACP inbound memory with byte backpressure

**Status:** accepted
**Date:** 2026-12-01
**Area:** protocol, backend

## Context

Issue #5597 reported agentctl heaps above 42 GiB and repeated host OOM kills with several OMP ACP sessions.
Live heap profiles attributed 95% of sampled in-use memory to decoded `rawOutput` from `SessionToolCallUpdate.UnmarshalJSON`.
A later profile also showed growing raw JSON-RPC message allocations in the SDK receive loop.

Tool reports are bounded by `PrepareToolEvent` only after two count-only queues.
The SDK queue allows 131,072 notifications of up to 64 MiB each.
The adapter hand-off queue allows 4,096 decoded notifications.
When processing falls behind the provider, retained bytes depend on payload size, not on a configured limit.

## Decision

Bound both pre-preparation queues by encoded notification bytes, per agent connection.
At the bound, stop reading provider output so the operating-system pipe applies backpressure to the provider.
Admit one oversized notification alone so a valid large message still makes progress.
Keep notification order, content, and the existing count-overflow fail-fast behavior.

The forked SDK owns the receive-side budget and reports each notification's encoded size to its handler.
The ACP adapter owns the hand-off budget and releases it after its worker finishes the notification.
A rate-limited warning reports a paused reader. No operator setting or runtime flag is added.

## Consequences

Agentctl memory before preparation becomes proportional to the budgets and decoding expansion, not to provider output volume.
A slow consumer slows the provider instead of exhausting the host.
Responses that follow queued notifications wait for them, which matches the existing ordering contract.
Code on the notification path must never wait for an agent response, because the reader may be paused.

## Alternatives considered

- Drop or coalesce updates at the queue: violates lossless ordered delivery and the shell snapshot admission rules.
- Truncate `rawOutput` before normalization: changes shell tails, exit evidence, and recognizers that need full results.
- Close the connection when bytes exceed a limit: interrupts valid turns for the size of their output.
- Lower the count limits: overflow then fails healthy replays while large payloads remain unbounded.
- Rely on `GOMEMLIMIT`: increases GC work but cannot free memory that queues still reference.
