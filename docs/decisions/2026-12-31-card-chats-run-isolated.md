# ADR-2026-12-31-card-chats-run-isolated: Card tools run only in isolated card chats

**Status:** proposed
**Date:** 2026-12-31
**Area:** backend, frontend, protocol, security

## Context

A Home card that reads tasks waits for the person to click Allow. The chat that
writes it runs on the computer by default, where its process can call the Allow
route (sign-in off) or write a session into the database (sign-in on). The user
decided that agents that build cards run isolated by default.

A Docker container separates files and processes but not everything. It gets a
`host.docker.internal` alias, the chat's Kandev MCP tools can create tasks on
the host, and canvases and previews run agent-written pages on Kandev's origin.

## Decision

Card tools are offered only in a card chat, which the person chooses before the
first message. A card chat runs in Docker, has a short server-enforced action
list, serves no preview or canvas, and with sign-in off starts only after a
check that its container cannot connect to Kandev. There is no fallback to the
host. Only the person can opt out, through a setting no agent tool reaches.

Ordinary chats keep their executors and tools and lose the card tools.

## Consequences

Card building needs Docker, an image and an agent login that works there, or
an explicit opt-out. Where containers can reach the host's loopback, it also
needs sign-in. Asking an ordinary chat for a card no longer works; the person
starts a card chat.

The protection covers the building agent's process only. An allowed card is
trusted browser code, and other agents keep their current authority.

## Alternatives considered

- **Isolate every Home chat that can author.** It changes every administrator's
  everyday chat for a feature most chats do not use.
- **Offer card tools in every isolated chat.** Those chats would have to lose
  their other tools, or keep the way back to the host.
- **Require sign-in for all card building.** Simpler than the reach check, but
  burdens Linux installs where the container cannot reach Kandev.
- **A secret in the browser for Allow.** With sign-in off, anything the browser
  can fetch a process that reaches the server can fetch too.
- **Serve cards, canvases and previews from a separate origin.** It would
  protect against every agent, and is a much larger change.
- **A new process sandbox.** Docker already exists.

## Related specifications

- [Requirements](../specs/plugins/requirements/chat-home-card-isolation.md)
- [Design](../specs/plugins/system-design/chat-home-card-isolation.md)
