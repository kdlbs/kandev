---
id: "03-upstream-thinking-kind"
title: "Upstream thinking-kind proposal"
status: pending
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-AGENT-POSTED-MESSAGES-003
acceptance_criteria:
  - AC-AGENTS-AGENT-POSTED-MESSAGES-003.1
system_design:
  - ../../specs/agents/system-design/agent-posted-messages.md
---

# Task 03: Upstream Thinking-Kind Proposal

## Summary

Ask claude-agent-acp to report the kind of each thinking block on
`agent_thought_chunk`, so Kandev can tell narration from reasoning without
decoding signatures.

## In scope

- Re-run the existing-work search on `agentclientprotocol/claude-agent-acp`
  and `anthropics/claude-code` before drafting. On 2026-12-01 no
  claude-agent-acp issue or PR covered this.
- Confirm with `/acp-debug` against the pinned claude-agent-acp that thought
  chunks carry no signature or kind. Save one redacted frame as evidence.
- Determine whether the Agent SDK stream carries a per-block
  `thinkingDisplay` value (reported as `"updates"` for narration in Claude
  Code's stored blocks). Capture the SDK assistant message for one narration
  block, redacted.
- Draft an issue, and optionally a PR, for `agentclientprotocol/claude-agent-acp`
  proposing that `agent_thought_chunk` forward that value as
  `_meta.claudeCode.thinkingDisplay`. If the SDK stream lacks it, the draft
  asks Claude Code to expose it instead. Reference anthropics/claude-code#95764
  and #106043.
- Show the draft to the user. Post it only after explicit approval, without
  personal identifiers or Kandev-internal details.
- Record the agreed key, value set, and first shipping version in the system
  design's Narration kind section.

## Out of scope

- Any Kandev code change.
- Forking or patching claude-agent-acp.

## Acceptance

- Evidence frame and draft exist and the user has reviewed the draft.
- After upstream agrees, the system design names the exact contract and
  version, and Task 04 is unblocked.

## Verification

```bash
# From the repository root:
python3 scripts/lint-spec-files.py --all
python3 scripts/list-docs.py validate
```

## Files likely touched

- `docs/specs/agents/system-design/agent-posted-messages.md`
- `docs/plans/agent-posted-messages/task-03-upstream-thinking-kind.md`

## Dependencies

- None. Outward-facing posting requires explicit user approval.

## Risks

- Upstream may decline or choose another shape. Update the design before
  starting Task 04.
- The API marks narration only inside an undocumented signature. Upstream may
  need Anthropic SDK support to expose the kind reliably.

## Parallelism

`parallel-safe` with Tasks 01 and 02.

## Results

Pending.
