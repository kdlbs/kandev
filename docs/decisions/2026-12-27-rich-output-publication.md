# ADR-2026-12-27-rich-output-publication: Publish rich output at the built-in tool boundary

**Status:** accepted
**Date:** 2026-12-27
**Area:** protocol

## Context

An agent can receive a successful result while its transport drops the
composition. Even a correct adapter cannot reconstruct a call the agent never
reports. Different providers also use unrelated identifiers for MCP and chat.

## Decision

For new publication-enabled executions the authenticated built-in server
requests a durable transcript write before returning success. The backend owns
ordering and deduplication. Provider activity remains diagnostic. Keep the
[existing catalog and renderer](2026-10-08-json-render-native-rich-output.md)
and historical replay. This changes the origin of new presentations described
in the [native output decision](2026-08-14-kandev-native-agent-rich-output.md).

Publication-enabled agentctl instances require the versioned projection marker
on authenticated delivery requests. This prevents a backend rollback from
consuming journal entries whose rich-output field it cannot project. Entries
remain pending until a compatible backend reconnects.

## Consequences

Success implies recoverability, independent of client connection. Storage
failure can now fail a tool call. Rollout must distinguish old executions
from new ones and keep identities stable through retries. A rollback to a
backend without projection support blocks delivery for an enabled helper while
preserving journal entries; operators must restore a compatible backend rather
than switch that execution to legacy echo mode.

## Alternatives Considered

Adapter-only fixes still depend on complete echoes. A frontend cache cannot
recover across devices. Matching on title, time or body collapses legitimate
repeat calls. Retaining screenshots would change workspace access and retention.
