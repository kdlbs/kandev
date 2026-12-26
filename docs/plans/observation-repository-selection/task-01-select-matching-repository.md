---
id: "01-select-matching-repository"
specification_version: 1
title: "Select one matching repository"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-CHAT-PR-002
  - REQ-INTEGRATIONS-TASK-CHANGE-LINK-MCP-001
acceptance_criteria:
  - AC-INTEGRATIONS-CHAT-PR-002.2
  - AC-INTEGRATIONS-TASK-CHANGE-LINK-MCP-001.1
system_design:
  - ../../specs/integrations/system-design/chat-pr-links.md
  - ../../specs/integrations/system-design/task-change-link-mcp.md
---

# Task 01: Select one matching repository

## Summary

Resolve an observation URL to one workspace repository when several entries
match it. Prefer the entry attached to the task, then the oldest entry.

## In scope

- Repository choice in initial resolution and the matching recheck.
- The tool description and public documentation of that choice.

## Out of scope

- Repository deduplication, backfill, explicit management and UI.

## Acceptance

- With two matching entries and one attached, registration stores the attached
  repository ID and returns `linked`; a replay returns `already_linked`.
- With no attached match, the oldest entry is linked and a replay is idempotent.
- Unknown or denied targets still return `unavailable` and stay unlinked.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/backendapp/task_change_link_coordinator.go","apps/backend/internal/backendapp/task_change_observation_test.go","apps/backend/internal/github/service_task_pr_observation.go","apps/backend/internal/mcp/server/server.go","docs/public/automation-and-mcp.md"],"scenarios":[{"id":"attached-match","ac":["AC-INTEGRATIONS-CHAT-PR-002.2"],"owner":"01-select-matching-repository","setup":"two workspace entries for one GitHub repository, the newer attached to the task","action":"register a PR URL twice","expected":"one link with the attached repository ID, then already_linked","check":"Go coordinator test through resolver and verifier","surfaces":[]},{"id":"unattached-match","ac":["AC-INTEGRATIONS-CHAT-PR-002.2"],"owner":"01-select-matching-repository","setup":"two matching entries, neither attached","action":"register a PR URL twice","expected":"one link with the oldest repository ID, then already_linked","check":"Go coordinator test through resolver and verifier","surfaces":[]},{"id":"fails-closed","ac":["AC-INTEGRATIONS-TASK-CHANGE-LINK-MCP-001.1"],"owner":"01-select-matching-repository","setup":"no matching entry, or a denied provider read","action":"register a PR URL","expected":"unavailable and no new link","check":"existing Go coordinator tests","surfaces":[]}]}
```

## Verification

Highest risk: fixing only the first lookup, so the recheck still rejects the
link. The `attached-match` test passes the real verifier to the fake provider,
which exposes that failure.

```bash
(cd apps/backend && go test ./internal/backendapp -run 'TestTaskChangeCoordinator' -count=1)
(cd apps/backend && go test ./internal/mcp/handlers ./internal/mcp/server -count=1)
node scripts/validate-public-docs.mjs
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/backend/internal/backendapp/task_change_link_coordinator.go`
- `apps/backend/internal/backendapp/task_change_observation_test.go`
- `apps/backend/internal/github/service_task_pr_observation.go` (comment)
- `apps/backend/internal/mcp/server/server.go`
- `docs/public/automation-and-mcp.md`

## Dependencies

None.

## Risks

- Choosing an entry other than the attached one could duplicate a watched PR.

## Parallelism

`sequential`

## Inputs

- [Registration design](../../specs/integrations/system-design/chat-pr-links.md#registration)
- [Root cause and selection order](plan.md#root-cause)

## Results

Attempt 2 repeats the checks after a tool description correction.

```json
[
 {
  "id": "attached-match",
  "attempt": 1,
  "revision": "8b8ef74eb83f (dirty)",
  "digest": "d6f4d1710477c25a152960f82c9dea926de63e6a6613fc7fd9064f6b5653f056",
  "observed": "Linked with the attached repository ID through resolver and verifier; replay returned already_linked with one link. Failed with unavailable before the correction.",
  "evidence": [
   "~/.cache/kdev-control/runs/observation-repository-selection/coordinator.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/observation-repository-selection/coordinator.log": "38d0a023272841ad235ed11b0c1a82bc1aca30afc78b05c635837923ae13ba6b"
  },
  "verdict": "pass"
 },
 {
  "id": "unattached-match",
  "attempt": 1,
  "revision": "8b8ef74eb83f (dirty)",
  "digest": "d6f4d1710477c25a152960f82c9dea926de63e6a6613fc7fd9064f6b5653f056",
  "observed": "Linked with the oldest repository ID; replay returned already_linked with one link. Failed with unavailable before the correction.",
  "evidence": [
   "~/.cache/kdev-control/runs/observation-repository-selection/coordinator.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/observation-repository-selection/coordinator.log": "38d0a023272841ad235ed11b0c1a82bc1aca30afc78b05c635837923ae13ba6b"
  },
  "verdict": "pass"
 },
 {
  "id": "fails-closed",
  "attempt": 1,
  "revision": "8b8ef74eb83f (dirty)",
  "digest": "d6f4d1710477c25a152960f82c9dea926de63e6a6613fc7fd9064f6b5653f056",
  "observed": "Unknown repository and denied provider read returned unavailable with no new link.",
  "evidence": [
   "~/.cache/kdev-control/runs/observation-repository-selection/coordinator.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/observation-repository-selection/coordinator.log": "38d0a023272841ad235ed11b0c1a82bc1aca30afc78b05c635837923ae13ba6b"
  },
  "verdict": "pass"
 },
 {
  "id": "attached-match",
  "attempt": 2,
  "revision": "8b8ef74eb83f (dirty)",
  "digest": "1676008ce58bb0fe8e52e2a069b7e795a07260712c23ecc7ceadfd1d06dd0724",
  "observed": "Linked with the attached repository ID through resolver and verifier; replay returned already_linked with one link. Failed with unavailable before the correction.",
  "evidence": [
   "~/.cache/kdev-control/runs/observation-repository-selection/coordinator-2.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/observation-repository-selection/coordinator-2.log": "3cf3f4a4b4cdb5ef513bd7768250b373fe783e259d248c6c0d5e8e5bbf0ff318"
  },
  "verdict": "pass",
  "resolution": "Repeated on current inputs after restoring the outside-checkout wording in the tool description."
 },
 {
  "id": "unattached-match",
  "attempt": 2,
  "revision": "8b8ef74eb83f (dirty)",
  "digest": "1676008ce58bb0fe8e52e2a069b7e795a07260712c23ecc7ceadfd1d06dd0724",
  "observed": "Linked with the oldest repository ID; replay returned already_linked with one link. Failed with unavailable before the correction.",
  "evidence": [
   "~/.cache/kdev-control/runs/observation-repository-selection/coordinator-2.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/observation-repository-selection/coordinator-2.log": "3cf3f4a4b4cdb5ef513bd7768250b373fe783e259d248c6c0d5e8e5bbf0ff318"
  },
  "verdict": "pass",
  "resolution": "Repeated on current inputs after restoring the outside-checkout wording in the tool description."
 },
 {
  "id": "fails-closed",
  "attempt": 2,
  "revision": "8b8ef74eb83f (dirty)",
  "digest": "1676008ce58bb0fe8e52e2a069b7e795a07260712c23ecc7ceadfd1d06dd0724",
  "observed": "Unknown repository and denied provider read returned unavailable with no new link.",
  "evidence": [
   "~/.cache/kdev-control/runs/observation-repository-selection/coordinator-2.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/observation-repository-selection/coordinator-2.log": "3cf3f4a4b4cdb5ef513bd7768250b373fe783e259d248c6c0d5e8e5bbf0ff318"
  },
  "verdict": "pass",
  "resolution": "Repeated on current inputs after restoring the outside-checkout wording in the tool description."
 }
]
```
