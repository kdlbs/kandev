---
created: 2026-12-28
status: done
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-008
  - REQ-AGENTS-NATIVE-SUGGEST-001
  - REQ-AGENTS-ANTIGRAVITY-ACP-013
system_design:
  - ../../specs/agents/system-design/background-work-opencode.md
  - ../../specs/agents/system-design/native-prompt-suggestion-capability.md
  - ../../specs/agents/system-design/antigravity-acp-agent.md
legacy_specs: []
---

# Remove the remaining provider release lists

## Overview

Provider features must depend on capabilities or live evidence. Exact release
lists go stale with each pin update and silently turn features off. The
[first package](../managed-runtime-pin-qualification/plan.md) removes the Codex
list. This package removes the other three.

## Release lists found

| Provider | Feature | Listed | Pinned |
| --- | --- | --- | --- |
| OpenCode (plugin and agentctl) | Wakeup pause and confirmed interruption | 2.4.2, 2.5.1, 2.6.3 | 2.6.7 |
| Claude bridge | Prompt suggestions | 0.81.2, 0.100.0 | 0.120.1 |
| Antigravity standalone | Refusal means quota | 1.4.5 | Not pinned here |


## Work orders

Each work order depends on the whole first package. They are independent of each
other, so a failed OpenCode conformance run does not block the rest.

- [x] [Task 01: Negotiate OpenCode wakeup control](task-01-opencode-control.md)
- [x] [Task 02: Recognize Claude suggestions by identity](task-02-claude-suggestions.md)
- [x] [Task 03: Classify Antigravity refusals from evidence](task-03-antigravity-refusal.md)

## Delivery

One pull request, opened after the first package merges, so its dependency links
resolve on main. It carries this package, its code and these specification edits:

- `docs/specs/agents/system-design/background-work-opencode.md`
- `docs/specs/agents/system-design/native-prompt-suggestion-capability.md`
- `docs/specs/agents/system-design/antigravity-acp-agent.md`
- `docs/specs/agents/system-design/antigravity-cli-end-turn-errors.md`
- `docs/specs/agents/requirements/native-prompt-suggestion-capability.md`
- `docs/specs/agents/requirements/antigravity-acp-agent.md`
- `docs/specs/agents/requirements/antigravity-cli-end-turn-errors.md`

## Risks and exclusions

- Minimum versions stay. A new release passes them without an edit.
- OpenCode proxy qualification remains unresolved from #6352 and is out of scope.
- An unexplained standalone Antigravity refusal becomes an unknown-cause error, not
  quota. See task 03.
