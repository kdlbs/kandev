---
id: "01-drop-dynamic-badge"
specification_version: 1
title: "Drop the badge for Dynamic"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-DYNAMIC-AGENT-ROUTING-001
acceptance_criteria:
  - AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.33
system_design:
  - ../../specs/agents/system-design/dynamic-agent-menu-badge.md
---

# Task 01: Drop the badge for Dynamic

## Scope and acceptance

- The Dynamic row in the Settings menu has no Not installed badge.
- An undetected CLI agent still has it.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/app-sidebar/sections/settings/settings-menu-branches.ts",
    "apps/web/components/app-sidebar/sections/settings/settings-menu-branches.test.ts",
    "apps/web/e2e/tests/settings/dynamic-agent-menu-badge.spec.ts"
  ],
  "scenarios": [
    {
      "id": "dynamic-row",
      "owner": "01-drop-dynamic-badge",
      "ac": ["AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.33"],
      "verification_kind": "simulated",
      "setup": "A Dynamic profile and a CLI agent that discovery reports as undetected.",
      "action": "Open the Agents branch of the Settings menu.",
      "expected": "The CLI agent has a Not installed badge and Dynamic has none.",
      "check": "settings-menu-branches.test.ts and dynamic-agent-menu-badge.spec.ts.",
      "surfaces": []
    }
  ]
}
```

## Verification

```bash
pnpm --dir apps/web exec vitest run components/app-sidebar/sections/settings/settings-menu-branches.test.ts
pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/settings/dynamic-agent-menu-badge.spec.ts
```

## Results

```json
[
  {
    "id": "dynamic-row",
    "attempt": 1,
    "revision": "3e59dca7c + working tree",
    "digest": "fd49c5032a5263b7b8a20da965cd7cb09ae4d90f9ee7b52a5a10274674262aed",
    "proof_kind": "simulated",
    "observed": "The unit test and the browser test failed without the change because Dynamic had the badge. With the change both pass, and the undetected Mock agent keeps its badge.",
    "commands": [
      "pnpm --dir apps/web exec vitest run components/app-sidebar/sections/settings/settings-menu-branches.test.ts",
      "CAPTURE_PR_ASSETS=1 pnpm --dir apps/web e2e:run --host --shards 1 tests/settings/dynamic-agent-menu-badge.spec.ts -- --retries=0 --workers=1"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/dynamic-agent-menu-badge/checks.log",
      "~/.cache/kdev-control/runs/dynamic-agent-menu-badge/e2e.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/dynamic-agent-menu-badge/checks.log": "d18d90ab8c9d5fefe70b8f7513eee8b1678d854fe6e26e4a068cf742d178674e",
      "~/.cache/kdev-control/runs/dynamic-agent-menu-badge/e2e.log": "9a0317a9ca6ff4f732500d4ac63208341d4f4800a4b993122c75595449756a8a"
    },
    "verdict": "pass"
  }
]
```
