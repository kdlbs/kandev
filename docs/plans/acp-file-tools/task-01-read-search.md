---
id: "01-read-search"
specification_version: 1
title: "Preserve read ranges and search scope"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-ACP-FILE-TOOLS-001
system_design:
  - ../../specs/agents/system-design/acp-file-tools.md
acceptance_criteria:
  - AC-AGENTS-ACP-FILE-TOOLS-001.1
  - AC-AGENTS-ACP-FILE-TOOLS-001.2
---

# Task 01: Preserve read ranges and search scope

## Summary

Preserve read and search details through initial calls and updates. Extend existing provider enrichers and register Antigravity.

## In scope

Normalize valid bounds, retain late fields, distinguish grep filters from discovery and constrain Codex title parsing. Extend golden cases with minimal in-memory fixtures.

## Out of scope

File mutations, shell inference and chat markup.

## Acceptance

- Lines 2–3 survive late updates. Missing and invalid ranges stay absent.
- Query needle_old, directory . and *.txt filter stay distinct. Glob alone remains a glob. Structured input wins.


## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_tools.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/enricher.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/enricher_claude.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/enricher_opencode.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/enricher_codex.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/enricher_antigravity.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/enricher_file_tools_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/enricher_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/normalize.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/normalize_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/tool_evidence.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/tools.go",
    "apps/backend/internal/agentctl/types/streams/tool_payload.go",
    "apps/backend/internal/agentctl/types/streams/tool_read_fields.go",
    "apps/backend/internal/agentctl/types/streams/tool_search_fields.go"
  ],
  "scenarios": [
    {
      "id": "ranges",
      "ac": [
        "AC-AGENTS-ACP-FILE-TOOLS-001.1"
      ],
      "setup": "Claude and OpenCode partial fields, Antigravity bounds, Codex path only",
      "action": "Replay initial and split read fields including reversed, overflow and multi-path selectors",
      "expected": "Lines 2–3 survive late updates. Missing and invalid ranges stay absent.",
      "check": "TestAgentEnrichment_GoldenFixtures and TestNormalizeToolCall on normalized read payloads",
      "surfaces": [],
      "risk": "high",
      "cadence": "early",
      "owner": "01-read-search"
    },
    {
      "id": "filters",
      "ac": [
        "AC-AGENTS-ACP-FILE-TOOLS-001.2"
      ],
      "setup": "OpenCode grep and glob, Codex titles and structured commands",
      "action": "Apply pattern, include and directory updates and conflicting or malformed quotes",
      "expected": "Query needle_old, directory . and *.txt filter stay distinct. Glob alone remains a glob. Structured input wins.",
      "check": "TestCodexTitleHints, TestCodexParsedCmdSearch and TestAgentEnrichment_GoldenFixtures on code_search",
      "surfaces": [],
      "owner": "01-read-search"
    }
  ]
}
```

## Verification

**ranges** (AC-AGENTS-ACP-FILE-TOOLS-001.1). Claude and OpenCode partial fields, Antigravity bounds, Codex path only. Replay initial and split read fields including reversed, overflow and multi-path selectors. Lines 2–3 survive late updates. Missing and invalid ranges stay absent. Use TestAgentEnrichment_GoldenFixtures and TestNormalizeToolCall on normalized read payloads.

**filters** (AC-AGENTS-ACP-FILE-TOOLS-001.2). OpenCode grep and glob, Codex titles and structured commands. Apply pattern, include and directory updates and conflicting or malformed quotes. Query needle_old, directory . and *.txt filter stay distinct. Glob alone remains a glob. Structured input wins. Use TestCodexTitleHints, TestCodexParsedCmdSearch and TestAgentEnrichment_GoldenFixtures on code_search.

Nonvisual boundary. Record the focused Go result and sanitized expected versus observed fields. Keep raw captures out of Git. Run before chat integration.

An early hint can shadow a later structured query. Send both in reverse priority order.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agentctl/server/adapter/transport/acp -run 'TestAgentEnrichment_GoldenFixtures|TestCodexTitleHints|TestCodexParsedCmdSearch|TestNormalizeToolCall' -count=1)
```

## Files likely touched

- `apps/backend/internal/agentctl/server/adapter/transport/acp/normalize.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/enricher.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/enricher_claude.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/enricher_opencode.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/enricher_codex.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/enricher_antigravity.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/enricher_test.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/tools.go`
- `apps/backend/internal/agentctl/types/streams/tool_payload.go`

## Dependencies

None.

## Risks

An early hint can shadow a later structured query. Send both in reverse priority order.

## Parallelism

`sequential` because the provider enrichers are shared.

## Inputs

[Requirement](../../specs/agents/requirements/acp-file-tools.md) and
[design](../../specs/agents/system-design/acp-file-tools.md). Use the [provider matrix](plan.md#technical-approach)
and existing golden enrichment and tool file opening cases. Add any additional
changed inputs to Scenarios before recording proof.

## Results

The focused ACP Go test command passed. Both verification scenarios rely on the sanitized provider enrichment and normalization fixtures; the command log is retained with its SHA-256 below.

```json
[
  {
    "id": "ranges",
    "attempt": 1,
    "revision": "3044a5a369ead91bd3e58923c4125f862b760a8e",
    "observed": "The focused ACP Go command passed (ok, 0.047s). Golden provider cases cover Claude, OpenCode, Antigravity and Codex fragments: valid partial bounds (including inclusive Antigravity start/end and OpenCode offset/limit) survive split updates, while missing, reversed, overflowing or ambiguous bounds stay absent and multi-file selectors never borrow a sibling range.",
    "digest": "b18dd948c6b997b91a822228999bee24936257d4f7e8ec5da91aad10fd4b8da9",
    "verdict": "pass",
    "evidence": [
      "docs/plans/acp-file-tools/evidence/task-01-go-tests.txt"
    ],
    "sha256": {
      "docs/plans/acp-file-tools/evidence/task-01-go-tests.txt": "c613437bb3ad5856645b82ec8f131613eb3d4bd88ba83e00bf2f0a2955d16bad"
    }
  },
  {
    "id": "ranges",
    "attempt": 2,
    "revision": "3044a5a369ead91bd3e58923c4125f862b760a8e",
    "observed": "Reran the focused ACP Go command after the correction pass (ok). Golden provider cases cover Claude, OpenCode, Antigravity and Codex fragments: valid partial bounds (including inclusive Antigravity start/end and OpenCode offset/limit) survive split updates, while missing, reversed, overflowing or ambiguous bounds stay absent and multi-file selectors never borrow a sibling range.",
    "digest": "1987db6a090e0679c7e9a85344f7ffe1ad41ff441ef118fbceedc77d8e2df3a1",
    "verdict": "pass",
    "evidence": [
      "docs/plans/acp-file-tools/evidence/task-01-go-tests.txt"
    ],
    "sha256": {
      "docs/plans/acp-file-tools/evidence/task-01-go-tests.txt": "bdbd80bac4b2c0dc061294367cb5406dba0d4f0ed9273019d1c9db8eff1f5c44"
    },
    "resolution": "Independent review found normalization blockers; corrected diff ambiguity and context merging, bounded Myers counts, complete-hunk validation, v2 path handling and Codex content/count checks, and made E2E evidence capture opt-in. Reran the declared checks."
  },
  {
    "id": "filters",
    "attempt": 1,
    "revision": "3044a5a369ead91bd3e58923c4125f862b760a8e",
    "observed": "The same focused ACP Go command passed. Provider enrichment keeps query, search directory and glob distinct, preserves a glob-only tool, and gives structured fields precedence over Codex quoted-title hints; malformed or ambiguous titles are rejected without adding 'for' or quotes to the query.",
    "digest": "b18dd948c6b997b91a822228999bee24936257d4f7e8ec5da91aad10fd4b8da9",
    "verdict": "pass",
    "evidence": [
      "docs/plans/acp-file-tools/evidence/task-01-go-tests.txt"
    ],
    "sha256": {
      "docs/plans/acp-file-tools/evidence/task-01-go-tests.txt": "c613437bb3ad5856645b82ec8f131613eb3d4bd88ba83e00bf2f0a2955d16bad"
    }
  },
  {
    "id": "filters",
    "attempt": 2,
    "revision": "3044a5a369ead91bd3e58923c4125f862b760a8e",
    "observed": "Reran the focused ACP Go command after the correction pass (ok). Provider enrichment keeps query, search directory and glob distinct, preserves glob-only discovery, gives structured fields precedence over Codex quoted-title hints, and rejects malformed or ambiguous titles without inventing a query.",
    "digest": "1987db6a090e0679c7e9a85344f7ffe1ad41ff441ef118fbceedc77d8e2df3a1",
    "verdict": "pass",
    "evidence": [
      "docs/plans/acp-file-tools/evidence/task-01-go-tests.txt"
    ],
    "sha256": {
      "docs/plans/acp-file-tools/evidence/task-01-go-tests.txt": "bdbd80bac4b2c0dc061294367cb5406dba0d4f0ed9273019d1c9db8eff1f5c44"
    },
    "resolution": "Independent review found normalization blockers; corrected diff ambiguity and context merging, bounded Myers counts, complete-hunk validation, v2 path handling and Codex content/count checks, and made E2E evidence capture opt-in. Reran the declared checks."
  },
  {
    "id": "ranges",
    "attempt": 3,
    "revision": "3044a5a369ead91bd3e58923c4125f862b760a8e",
    "observed": "Reran the focused ACP Go command after the adjacent recheck correction (ok). Golden provider cases cover Claude, OpenCode, Antigravity and Codex fragments: valid partial bounds survive split updates, while missing, reversed, overflowing or ambiguous bounds stay absent and multi-file selectors never borrow a sibling range.",
    "digest": "508b107291fe7c0f18d24a190d162cbc19a5c6dacebd27f60708aa342c5c82b7",
    "verdict": "pass",
    "evidence": [
      "docs/plans/acp-file-tools/evidence/task-01-go-tests.txt"
    ],
    "sha256": {
      "docs/plans/acp-file-tools/evidence/task-01-go-tests.txt": "de6c7635ea786bc43ef3b8123b448e9e9830a2677a0331d7f1947f45efc86bd5"
    },
    "resolution": "Independent adjacent recheck found v2 partial rawInput and overlapping-hunk regressions. Merged partial rawInput fields across updates and suppressed totals for overlapping/shared hunks; reran the declared check."
  },
  {
    "id": "filters",
    "attempt": 3,
    "revision": "3044a5a369ead91bd3e58923c4125f862b760a8e",
    "observed": "Reran the focused ACP Go command after the adjacent recheck correction (ok). Provider enrichment keeps query, search directory and glob distinct, preserves glob-only discovery, gives structured fields precedence over Codex quoted-title hints, and rejects malformed or ambiguous titles.",
    "digest": "508b107291fe7c0f18d24a190d162cbc19a5c6dacebd27f60708aa342c5c82b7",
    "verdict": "pass",
    "evidence": [
      "docs/plans/acp-file-tools/evidence/task-01-go-tests.txt"
    ],
    "sha256": {
      "docs/plans/acp-file-tools/evidence/task-01-go-tests.txt": "de6c7635ea786bc43ef3b8123b448e9e9830a2677a0331d7f1947f45efc86bd5"
    },
    "resolution": "Independent adjacent recheck found v2 partial rawInput and overlapping-hunk regressions. Merged partial rawInput fields across updates and suppressed totals for overlapping/shared hunks; reran the declared check."
  },
  {
    "id": "ranges",
    "attempt": 4,
    "revision": "3044a5a369ead91bd3e58923c4125f862b760a8e",
    "observed": "Reran the focused ACP Go command after the retarget correction (ok). Golden provider cases cover Claude, OpenCode, Antigravity and Codex fragments: valid partial bounds survive split updates, while missing, reversed, overflowing or ambiguous bounds stay absent and multi-file selectors never borrow a sibling range.",
    "digest": "48b162699f8a691de690c8f6fcc12a750c4a67b30cd17a758299ee073adbe4af",
    "verdict": "pass",
    "evidence": [
      "docs/plans/acp-file-tools/evidence/task-01-go-tests.txt"
    ],
    "sha256": {
      "docs/plans/acp-file-tools/evidence/task-01-go-tests.txt": "efca5f09295afb1eda9d4f027826e568b4ab78bf80672acb3af4aa71740254ee"
    },
    "resolution": "Independent retarget recheck found v2 partial rawInput merges inherited fields across conflicting targets. Scoped merge compatibility across path aliases and locations with omission and range suppression; reran the declared check."
  },
  {
    "id": "filters",
    "attempt": 4,
    "revision": "3044a5a369ead91bd3e58923c4125f862b760a8e",
    "observed": "Reran the focused ACP Go command after the retarget correction (ok). Provider enrichment keeps query, search directory and glob distinct, preserves glob-only discovery, gives structured fields precedence over Codex quoted-title hints, and rejects malformed or ambiguous titles.",
    "digest": "48b162699f8a691de690c8f6fcc12a750c4a67b30cd17a758299ee073adbe4af",
    "verdict": "pass",
    "evidence": [
      "docs/plans/acp-file-tools/evidence/task-01-go-tests.txt"
    ],
    "sha256": {
      "docs/plans/acp-file-tools/evidence/task-01-go-tests.txt": "efca5f09295afb1eda9d4f027826e568b4ab78bf80672acb3af4aa71740254ee"
    },
    "resolution": "Independent retarget recheck found v2 partial rawInput merges inherited fields across conflicting targets. Scoped merge compatibility across path aliases and locations with omission and range suppression; reran the declared check."
  },
  {
    "id": "ranges",
    "attempt": 5,
    "revision": "3044a5a369ead91bd3e58923c4125f862b760a8e",
    "observed": "Reran the focused ACP Go command after the PR review corrections (ok). Golden provider cases and new regressions confirm split replacement fields retain both old and new text across Claude, OpenCode and Antigravity, explicit empty values stay distinct, conflicting read bounds do not change the established target range, and unresolved bounds remain absent.",
    "digest": "5fe525deb07a95f69024d1749ab462a83ffb8958ba647a02d9296c10c8910410",
    "verdict": "pass",
    "evidence": [
      "docs/plans/acp-file-tools/evidence/task-01-go-tests.txt"
    ],
    "sha256": {
      "docs/plans/acp-file-tools/evidence/task-01-go-tests.txt": "7a6f9b0aa6a4909cc5ead41d52564f5a2f27da56ab02396fae24c0eed4fb4a0f"
    },
    "resolution": "PR review found split replacement fields lost their counterpart, conflicting path bounds applied to the retained target, and Codex treated insertion hunks as full writes. Corrected field retention, bound target checks and creation evidence, added focused regressions, and reran the focused command plus affected package suites."
  },
  {
    "id": "filters",
    "attempt": 5,
    "revision": "3044a5a369ead91bd3e58923c4125f862b760a8e",
    "observed": "Reran the focused ACP Go command after the PR review corrections (ok). Query, search directory and glob remain distinct, structured values retain precedence over Codex title hints, and added regressions cover split replacement fields without regressing search normalization.",
    "digest": "5fe525deb07a95f69024d1749ab462a83ffb8958ba647a02d9296c10c8910410",
    "verdict": "pass",
    "evidence": [
      "docs/plans/acp-file-tools/evidence/task-01-go-tests.txt"
    ],
    "sha256": {
      "docs/plans/acp-file-tools/evidence/task-01-go-tests.txt": "7a6f9b0aa6a4909cc5ead41d52564f5a2f27da56ab02396fae24c0eed4fb4a0f"
    },
    "resolution": "PR review found split replacement fields lost their counterpart, conflicting path bounds applied to the retained target, and Codex treated insertion hunks as full writes. Corrected field retention, bound target checks and creation evidence, added focused regressions, and reran the focused command plus affected package suites."
  },
  {
    "id": "ranges",
    "attempt": 6,
    "revision": "3044a5a369ead91bd3e58923c4125f862b760a8e",
    "observed": "Reran the focused ACP Go command after the replay retention correction (ok). Golden provider cases and new regressions confirm split replacement fields retain both old and new text across Claude, OpenCode and Antigravity, explicit empty values stay distinct, conflicting read bounds do not change the established target range, and unresolved bounds remain absent.",
    "digest": "b206857749b66409c0f551bdbf7b09735be9ef50563ae9f392597e58926492c2",
    "verdict": "pass",
    "evidence": [
      "docs/plans/acp-file-tools/evidence/task-01-go-tests.txt"
    ],
    "sha256": {
      "docs/plans/acp-file-tools/evidence/task-01-go-tests.txt": "56c3dcbe53c7a8c4ecb256f0a34a3630da624b6db0cd1d571a0a557b1d49ff4d"
    },
    "resolution": "PR review found split replacement fields lost their counterpart, conflicting path bounds applied to the retained target, and Codex treated insertion hunks as full writes; renewal review also caught replay losing selected evidence. Corrected field retention, bound target checks, creation evidence and v2 replay evidence capture, added focused regressions, and reran the focused command plus affected package suites."
  },
  {
    "id": "filters",
    "attempt": 6,
    "revision": "3044a5a369ead91bd3e58923c4125f862b760a8e",
    "observed": "Reran the focused ACP Go command after the replay retention correction (ok). Query, search directory and glob remain distinct, structured values retain precedence over Codex title hints, and added regressions cover split replacement fields and v2 replay evidence without regressing search normalization.",
    "digest": "b206857749b66409c0f551bdbf7b09735be9ef50563ae9f392597e58926492c2",
    "verdict": "pass",
    "evidence": [
      "docs/plans/acp-file-tools/evidence/task-01-go-tests.txt"
    ],
    "sha256": {
      "docs/plans/acp-file-tools/evidence/task-01-go-tests.txt": "56c3dcbe53c7a8c4ecb256f0a34a3630da624b6db0cd1d571a0a557b1d49ff4d"
    },
    "resolution": "PR review found split replacement fields lost their counterpart, conflicting path bounds applied to the retained target, and Codex treated insertion hunks as full writes; renewal review also caught replay losing selected evidence. Corrected field retention, bound target checks, creation evidence and v2 replay evidence capture, added focused regressions, and reran the focused command plus affected package suites."
  },
  {
    "id": "ranges",
    "attempt": 7,
    "revision": "3044a5a369ead91bd3e58923c4125f862b760a8e",
    "observed": "Reran the focused ACP Go command after the static-check constant cleanup (ok). Golden provider cases and read/search regressions remain unchanged; scoped Go lint reports 0 issues and full affected suites pass.",
    "digest": "91b3e2c4233a9191412801d960c9f84b7ad1292ade23ec3875cf9333e13387b3",
    "verdict": "pass",
    "evidence": [
      "docs/plans/acp-file-tools/evidence/task-01-go-tests.txt"
    ],
    "sha256": {
      "docs/plans/acp-file-tools/evidence/task-01-go-tests.txt": "8f8cb93b3e36552470e7fbb454f9f759ca41573aa26ba3e2ea3d6a02df46256d"
    },
    "resolution": "CI Backend Static Checks reported goconst on the ACP v2 failed-status switch literal after the replay correction. Reused the existing toolStatusError constant, reran the focused and full affected Go suites plus scoped lint, and refreshed proof."
  },
  {
    "id": "filters",
    "attempt": 7,
    "revision": "3044a5a369ead91bd3e58923c4125f862b760a8e",
    "observed": "Reran the focused ACP Go command after the static-check constant cleanup (ok). Golden provider cases and read/search regressions remain unchanged; scoped Go lint reports 0 issues and full affected suites pass.",
    "digest": "91b3e2c4233a9191412801d960c9f84b7ad1292ade23ec3875cf9333e13387b3",
    "verdict": "pass",
    "evidence": [
      "docs/plans/acp-file-tools/evidence/task-01-go-tests.txt"
    ],
    "sha256": {
      "docs/plans/acp-file-tools/evidence/task-01-go-tests.txt": "8f8cb93b3e36552470e7fbb454f9f759ca41573aa26ba3e2ea3d6a02df46256d"
    },
    "resolution": "CI Backend Static Checks reported goconst on the ACP v2 failed-status switch literal after the replay correction. Reused the existing toolStatusError constant, reran the focused and full affected Go suites plus scoped lint, and refreshed proof."
  }
]
```
