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

## ASCII UI preview

### UI-01: Expanded Agents branch

See the [plan preview](plan.md#ui-01-expanded-agents-branch). The sidebar uses
the same badge rule as the touch rows on the phone Settings index (`/settings`).

```text
Before                         After
Agents (expanded)              Agents (expanded)
  Mock     [Not installed]       Mock     [Not installed]
  Dynamic  [Not installed]       Dynamic
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/app-sidebar/sections/settings/settings-menu-branches.ts",
    "apps/web/components/app-sidebar/sections/settings/settings-menu-branches.test.ts",
    "apps/web/e2e/tests/settings/dynamic-agent-menu-badge-fixture.ts",
    "apps/web/e2e/tests/settings/dynamic-agent-menu-badge.spec.ts",
    "apps/web/e2e/tests/settings/mobile-dynamic-agent-menu-badge.spec.ts"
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
      "check": "settings-menu-branches.test.ts and the desktop and phone Dynamic agent menu badge specs.",
      "surfaces": ["desktop-settings-menu", "phone-settings-index"]
    }
  ]
}
```

## Verification

```bash
pnpm --dir apps/web exec vitest run components/app-sidebar/sections/settings/settings-menu-branches.test.ts
CAPTURE_PR_ASSETS=1 pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/settings/dynamic-agent-menu-badge.spec.ts -- --retries=0
CAPTURE_PR_ASSETS=1 pnpm --dir apps/web e2e:run --host --reuse-build --shards 1 --project mobile-chrome tests/settings/mobile-dynamic-agent-menu-badge.spec.ts -- --retries=0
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
  },
  {
    "id": "dynamic-row",
    "attempt": 2,
    "revision": "74c643bc959fcd87184e1f0eb5026097cc88e960 + working tree",
    "digest": "3b233636b7f40036aac5025606ea7f29005e370d484549526628e386bad302df",
    "proof_kind": "simulated",
    "resolution": "Reran the focused checks after synchronizing discovery, protecting teardown, and adding coverage for the phone Settings index.",
    "observed": "All 37 menu unit tests passed. The desktop and phone browser tests each passed without retries. Both captures show the badge on Mock only.",
    "evidence": [
      "~/.cache/kdev-control/runs/pr-6111-maintainer-fixup/desktop.log",
      "~/.cache/kdev-control/runs/pr-6111-maintainer-fixup/phone-final.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/pr-6111-maintainer-fixup/desktop.log": "a941fd2b59d2fbb99475acc990113ed72061325cd78ba193bf688ef4277d40bf",
      "~/.cache/kdev-control/runs/pr-6111-maintainer-fixup/desktop.png": "1af8184d780c0f0f34f7192cbc9af96cdcadaa13d6072d1fa0a76647097908b5",
      "~/.cache/kdev-control/runs/pr-6111-maintainer-fixup/phone-final.log": "3a07381dc4acf376a95b300b6dc32e8fb78083a9ee31987e6217a3e3c8c5a0b2",
      "~/.cache/kdev-control/runs/pr-6111-maintainer-fixup/phone-final.png": "1c20a01adb98c71b7079dde0659e48865370bae0124bc8dd25473703ee1dd058"
    },
    "review": {
      "desktop-settings-menu": {
        "capture": "~/.cache/kdev-control/runs/pr-6111-maintainer-fixup/desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Both agent rows appear in the existing Settings sidebar.",
        "visual_verdict": "pass",
        "visual": "The expanded Agents branch shows Not installed beside Mock, but not beside Dynamic."
      },
      "phone-settings-index": {
        "capture": "~/.cache/kdev-control/runs/pr-6111-maintainer-fixup/phone-final.png",
        "simplicity_verdict": "pass",
        "simplicity": "The Agents branch opens with one tap on the existing Settings index.",
        "visual_verdict": "pass",
        "visual": "Both agent rows are readable, with Not installed visible only beside Mock."
      }
    },
    "verdict": "pass"
  }
]
```
