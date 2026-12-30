---
status: active
system: agents
created: 2026-11-23
owners:
  - kandev
---

# ACP version negotiation requirements

## Overview

The Agent system owns the contract between Kandev and ACP agents.
Local, SSH and Remote Docker task chat negotiates the highest supported ACP version automatically.

## Requirements

### REQ-AGENTS-ACP-V2-001: Negotiate ACP v2 by default

- **AC-AGENTS-ACP-V2-001.1:** In prod, dev and e2e, ACP negotiation shall require no operator setting. Feature Toggles shall omit the preview control on desktop and phone. Previous environment and saved overrides shall have no effect.
- **AC-AGENTS-ACP-V2-001.2:** Every eligible local, SSH or Remote Docker structured ACP task chat shall offer v2 on launch, promotion and reconnect, regardless of provider, except Antigravity, which keeps v1. An agent started on a workspace that Kandev prepared earlier without an agent is such a launch. Use v2 when selected. Keep existing protocol choices outside that scope.
- **AC-AGENTS-ACP-V2-001.3:** If a candidate selects v1 or returns a recognizable legacy initialization response, Kandev opens a fresh v1 connection. An ambiguous response displays a launch error. Kandev attempts this fallback before session operations.

### REQ-AGENTS-ACP-V2-002: Use a negotiated session in Kandev

- **AC-AGENTS-ACP-V2-002.1:** A user can start a negotiated v2 session, choose an advertised model or mode, and send a prompt. Chat shows the answer and finishes the turn when the agent reports the foreground outcome.
- **AC-AGENTS-ACP-V2-002.2:** A user can cancel the foreground turn and answer supported permission requests and questions through Kandev, including those raised by a live agent notification after the foreground turn settles. Replies go only to the originating request and follow the session's existing approval policy.
- **AC-AGENTS-ACP-V2-002.3:** When the agent accepts a prompt and later reports a failure, Kandev shows the failure on that turn. If acceptance is uncertain, Kandev reports that state and avoids an automatic duplicate submission.
- **AC-AGENTS-ACP-V2-002.4:** Kandev attaches configured MCP servers that use an advertised transport. The session reports attachment evidence through the existing MCP diagnostics.
- **AC-AGENTS-ACP-V2-002.5:** Each ACP v2 prompt dispatch, including synthetic scheduled wake prompts, shall record a fresh turn-start baseline and emit one `turn_started` event for that session before provider prompt dispatch, clearing background-parking attestation from the prior turn. An admitted-but-aborted prompt and a provider-initiated continuation without prompt dispatch shall not advance the baseline; a native session change shall clear it.
- **AC-AGENTS-ACP-V2-002.6:** Provider-MCP replacement settlement shall use a provider-generation baseline independent of the prompt-dispatch liveness baseline. An idle restored session without a prompt shall remain replacement-eligible, while a provider-owned process started since attachment, including before the latest prompt, shall still block replacement until it settles.

- **AC-AGENTS-ACP-V2-002.7:** While the agent reports a background subagent as running, permission requests and questions from it or its nested subagents shall follow the session's existing approval policy, including when the main agent is idle. A pending request shall survive the end of the foreground turn and the start of the next one, and shall be withdrawn when the subagent finishes. After the user stops the session, requests from the subagents then running shall be refused until the next prompt. A subagent permission raised while the main agent is idle shall not open a turn or mark the session as running.

### REQ-AGENTS-ACP-V2-003: Restore the same conversation

- **AC-AGENTS-ACP-V2-003.1:** After reconnecting or restarting an agent, Kandev restores the saved native conversation and avoids duplicate messages and turn completion. If restoration fails, Kandev reports the failure and preserves the saved conversation ID.
- **AC-AGENTS-ACP-V2-003.2:** After a fresh connection falls back to v1, restore the saved native conversation through v1 or show a restore error without replacing the conversation.
- **AC-AGENTS-ACP-V2-003.3:** When a live v1 or v2 process survives an upgrade, preserve its protocol, history, pending interactions and stop controls. Allow subsequent prompts under ordinary admission rules without requiring a reconnect.

### REQ-AGENTS-ACP-V2-004: Verify the wire version

- **AC-AGENTS-ACP-V2-004.1:** A developer can select v1 or v2 in `acpdbg` and see the requested version, selected version, and the result of session setup in the capture.
- **AC-AGENTS-ACP-V2-004.2:** A v2 capture can show a prompt acknowledgement, foreground completion, and the replay boundary for a saved conversation. Agentctl records its selected version and any compatibility fallback without credentials or prompt content.

### REQ-AGENTS-ACP-V2-005: Preserve context usage across patches and replay

- **AC-AGENTS-ACP-V2-005.1:** Omitted counts shall retain prior values per session. Null clears only its field. Zero remains a known count. Malformed optional cost data shall leave valid counts usable.
- **AC-AGENTS-ACP-V2-005.2:** Successful attachment shall publish one merged replay snapshot before queued live patches. A failed attachment or a child update shall leave the active parent unchanged.
- **AC-AGENTS-ACP-V2-005.3:** Clearing usage shall remove stale measurements through reload without catalog fallback. A known positive capacity with unknown use shall show the pending ring. Missing capacity shall hide the ring.
- **AC-AGENTS-ACP-V2-005.4:** The client shall support advertised session deletion and individual tool cancellation independently of terminal cancellation. Kandev shall send neither operation automatically.

## Scope

Structured ACP task chat on local, worktree, SSH and Remote Docker executors
includes managed and user-installed binaries with ordinary credentials. Preserve
Local Docker, Kubernetes, Sprites, plugin, gateway, utility, passthrough and
non-ACP launch paths. Protocol selection grants no optional
provider capabilities.

## Implementation plans

[ACP v2 preview plan](../../../plans/acp-v2-preview/plan.md)

- [Protocol choice on prepared workspaces](../../../plans/acp-recovery-and-watch-links/plan.md)
- [Remote executors](../../../plans/acp-v2-remote-executors/plan.md)
- [Context and automatic negotiation](../../../plans/opencode-context-and-acp-defaults/plan.md)
