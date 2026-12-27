---
id: "02-registration"
specification_version: 1
title: "Reconcile work URLs"
status: done
wave: 2
depends_on: []
finishes_after: ["01-checkout"]
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-CHAT-PR-002
acceptance_criteria:
  - AC-INTEGRATIONS-CHAT-PR-002.1
system_design:
  - ../../specs/integrations/system-design/chat-pr-links.md
---


# Task 02: Reconcile work URLs

## Summary

Make the existing agent instruction actionable at URL confirmation and final
reporting in the GitHub creation and fixup workflows, for same-repository and
cross-repository PRs.

## In scope

When both tools are available, register each confirmed work URL individually
with manage_task_change_request_kandev using link and observation mode.
Read get_task_change_requests_kandev before completion and compare the entire
expected set. Cover CLI and REST creation, review and updates.

## Out of scope

Automatic transcript parsing, blocking publication, modifying existing
sessions, granting automation and changing the tool contract.

## Acceptance

- Both workflows cover every confirmed URL, including ordinary same-repository
  fixups, and ignore background examples.
- Missing links, partial reads and unavailable tools are disclosed accurately.
- Task registration and its required readback are allowed without persistent
  plan-update authorization; other task/session API use stays restricted.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".agents/skills/pr/SKILL.md",
    ".agents/skills/pr-fixup/SKILL.md",
    ".agents/skills/pr/references/task-registration.md",
    "apps/backend/internal/sysprompt/sysprompt.go",
    "apps/backend/internal/sysprompt/task_change_request_test.go"
  ],
  "scenarios": [
    {
      "id": "registration-rehearsal",
      "owner": "02-registration",
      "ac": ["AC-INTEGRATIONS-CHAT-PR-002.1"],
      "risk": "lightweight",
      "setup": "Use two confirmed work URLs, one background URL and a simulated task read containing only core.",
      "action": "Walk both skills with mock responses, including an ordinary same-repository fixup without plan-update authorization. Repeat with both links present, incomplete reads and missing tools.",
      "expected": "Each confirmed PR gets an individual observation link when equipped, no background URL is linked, and the task's links are read before final reporting. Only complete readback permits a complete registration report. Other task APIs remain gated by plan-update authorization.",
      "check": "Record before and after instruction locations, simulated calls and reports for each case alongside the prompt test output. Do not call live tools.",
      "surfaces": []
    }
  ]
}
```

## Verification

```bash
rg -n 'manage_task_change_request_kandev|get_task_change_requests_kandev|observation' .agents/skills/pr/SKILL.md .agents/skills/pr-fixup/SKILL.md .agents/skills/pr/references/task-registration.md
(cd apps/backend && go test -trimpath ./internal/sysprompt -run '^TestRegistrationGuidance$' -count=1 -v)
```

## Files likely touched

- `.agents/skills/pr/SKILL.md`
- `.agents/skills/pr-fixup/SKILL.md`
- `.agents/skills/pr/references/task-registration.md`

## Dependencies

Draft independently. Close after 01-checkout verifies discovery without agent help.

## Risks

Instructions guide agents but cannot enforce tool execution.

## Parallelism

Sequential.

## Inputs

See Scenarios and the chat PR design section covering agent guidance.

## Results

```json
[
  {
    "id": "registration-rehearsal",
    "attempt": 1,
    "revision": "954139563b74133f5317547a4ab5dbd3195f6dff",
    "digest": "2508b0d058ff295a18e3a1dd6297f9faf8854fbd88156865b25d56a9e228f84f",
    "observed": "The Verification commands and manual rehearsal covered both entry points. Registration is per work URL, excludes background links and requires complete readback to report success. The existing conditional prompt test passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/checkout-pr-48e351bf/guidance.txt",
      "/root/.cache/kdev-control/runs/checkout-pr-48e351bf/prompt.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/checkout-pr-48e351bf/guidance.txt": "1c67a378ad1b36e60af0951141c47d6e96c3e64a2c10e43b3fb3a0ba5f826031",
      "/root/.cache/kdev-control/runs/checkout-pr-48e351bf/prompt.txt": "3a4c2d2e8264c00f44e271a7b36f9e2bb24f4bc43659df6ff6d765bf42a585ae"
    },
    "verdict": "pass"
  },
  {
    "id": "registration-rehearsal",
    "attempt": 2,
    "revision": "954139563b74133f5317547a4ab5dbd3195f6dff",
    "digest": "33420278813b1ff2b4ea2db54c33185db05217a75f0078ab53710966529d1aa9",
    "observed": "Both PR workflows now direct agents to the shared task registration reference. The rehearsal covered two URLs, background URLs, incomplete reads, a denied link call and unavailable tools. The prompt guidance regression test passed again.",
    "evidence": [
      "/root/.cache/kdev-control/runs/checkout-pr-48e351bf/guidance-final.txt",
      "/root/.cache/kdev-control/runs/checkout-pr-48e351bf/prompt-final.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/checkout-pr-48e351bf/guidance-final.txt": "fcb5874df55dbe26e8b9addf372de6de66abc4fa6b238a8eb593ffbf92a82a82",
      "/root/.cache/kdev-control/runs/checkout-pr-48e351bf/prompt-final.txt": "070f20541cdd1b75efb010f923c11ddcd83ed50ba857de8a78c9ba07986c7fa8"
    },
    "verdict": "pass",
    "resolution": "Moved the instructions into a shared reference after harness lint found both skill files over their line limits. Repeated the registration rehearsal and prompt test against the updated paths."
  },
  {
    "id": "registration-rehearsal",
    "attempt": 3,
    "revision": "66a3e6c337c6e0eceaa254e4ca4fd90a3b70e257 + dirty checkout fixup",
    "digest": "bd405f4665c71b99e45c7df3c17e8f4ea5c8e0f029576b7e4096dec6609bc5aa",
    "observed": "The same-repository fixup path now uses per-URL task registration and readback independently of persistent plan updates. The instruction walkthrough covered multiple confirmed URLs, background URLs, incomplete reads, unavailable capabilities and the prompt guidance regression, which passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/checkout-pr-48e351bf/fixup-registration-rehearsal.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/checkout-pr-48e351bf/fixup-registration-rehearsal.txt": "2f652036e93987c550df6cc805ceb13b31d2de275d8462300578a8331a4b13b7"
    },
    "verdict": "pass",
    "resolution": "Updated the fixup instructions to make registration and readback required for ordinary same-repository PRs without authorizing unrelated task or session operations."
  }
]
```
