---
status: draft
system: tasks
created: 2026-12-29
requirements:
  - REQ-TASKS-AGENT-GENERATED-TITLES-002
owners:
  - kandev
---

# Agent-generated task titles

## Adopt owner-provided ACP task titles

REQ-TASKS-AGENT-GENERATED-TITLES-002 is enabled for Claude Agent ACP from 0.120.1 and OpenCode from 2.6.7. The prompt and tool stay for every agent, and the first accepted title wins. No agent is approved for suppressing them. See the [results and evidence](../../../plans/acp-schema-upgrade/task-15-owner-titles.md#results).

Apply the [refining decision](../../../decisions/2026-12-29-acp-owner-task-titles.md). Reuse the initial-turn owner claim and validate the session generation and live root provenance in the orchestrator. Gate ordinary Quick Chat on its first user request even when its process starts early. v1 and v2 must preserve explicit title presence and replay provenance through the stream. Omission leaves provider metadata unchanged, null clears only provider metadata. Suppress local set_title acknowledgements and normalized echoes as task candidates. When origin is ambiguous after an explicit rename, prefer the existing fallback.

Use a shared application operation around SetPendingAgentTitle and the existing branch renamer for the MCP handler and the ACP event. Authorize the bound task and owner. Validate and trim like the tool. Only the successful compare-and-set may publish and invoke RenameGeneratedBranchesForTaskTitle. Preserve per-repository explicit remote checkout, shared local executor and switched branch behavior. Keep the accepted title on branch failure. Never transfer ownership on failure. Manual edits always remain possible.

Freeze one qualification decision for prompt composition and MCP profile resolution before launch, including retries, initial submission recovery, workflows, eager Quick Chat and protocol fallback. Default to both fallback surfaces available. Suppress both only for a proven agent version and structured mode whose launch and fallback paths are known. Test headings on desktop and phone after task.updated and reload. No new title preference or automatic branch operation on ordinary human edits.

## Eligibility before ownership changes

An ACP event is not eligible just because it arrives first. Start with the tool as the only automatic source for unqualified agents, including Codex 2.18.0, Antigravity 1.6.4 and Grok 2.0.25. Do not queue their native titles as delayed winners. Evaluate Claude 0.120.1 and OpenCode 2.6.7 first. Qualify per version, protocol, prompt route and session kind after [instruction routing](../../agents/system-design/acp-session-events.md#route-stable-instructions-separately) has passed controlled checks. Neither append capability nor one good title qualifies an agent. A first accepted result wins only among eligible sources. A human edit still takes priority.

Before attempting a generated title write, reject any system-tag text, including escaped or mixed-case forms, and normalized raw prompt echoes or truncations. Compare with both original user text and the rendered prompt after Unicode, case and whitespace normalization and removal of trailing truncation markers. Reject a literal prefix even when short. Never strip injected text to salvage a candidate. If the comparison is unavailable keep native intake closed. Do not persist extra prompts or include rejected content in logs. Rejecting a candidate leaves ownership pending and the fallback usable. Human-supplied labels are outside this filter.
