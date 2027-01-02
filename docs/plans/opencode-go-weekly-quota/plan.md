---
created: 2027-01-02
status: implemented
requirements:
  - REQ-AGENTS-OPENCODE-CREDIT-001
system_design:
  - ../../specs/agents/system-design/opencode-credit-classification.md
legacy_specs: []
---

# OpenCode Go weekly quota

## Overview

The captured prompt returns `agent_runtime_error`. Removing only `OpenCode Go`
returns `quota_limited`. Restore period detection for the branded message.

## Scope

[Agent classification](../../specs/agents/requirements/opencode-credit-classification.md)
owns this backend change. Routing policy, UI, accounting and live prompts stay unchanged.

## Technical approach

Extend the OpenCode period rule with one optional product prefix and ignore
Markdown fenced examples. Keep the existing cadence list, rule identity,
structured precedence and reset handling.

## Tests

AC-AGENTS-OPENCODE-CREDIT-001.10 uses the captured prompt and controls at
the classifier boundary, including fenced and ordinary branded notices. No new UI or viewport behavior is specified.

## Work orders

- [x] [Task 01 – Recognize branded period notices](task-01-period.md)

## Risks

A loose prefix could turn generic internal errors into quota suspensions.
Require the complete diagnostic at the start of a line.

## Verification results

- `go test -trimpath -count=1 -v ./internal/agent/runtime/routingerr -run '^TestClassify_OpenCodeGoUsageLimit'` passed.
- `go test -trimpath -count=1 ./internal/agent/runtime/routingerr` passed.
- `python3 scripts/list-docs.py validate` passed.
- `python3 scripts/lint-spec-files.py --all` passed.
- `gofmt -l` for both changed Go files returned no files.
- `git diff --check` passed.
- The PR changelog entry validated against the base and head.
- The implementation handoff check passed before PR publication.
