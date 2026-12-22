---
id: "01-quiet-output"
specification_version: 1
title: "Preserve the output cursor through silence"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-010
acceptance_criteria:
  - AC-AGENTS-BACKGROUND-WORK-010.10
system_design:
  - ../../specs/agents/system-design/claude-background-shell-output.md
---

# Task 01 – Preserve the output cursor through silence

## Summary

Keep an activated Claude file stream available through a quiet period.
Deliver the unread tail once before the matching terminal update.

## In scope

- First extend `checkClaudeShellOutputStream` with the injected clock pattern
  from `TestClaudeShellOutputFollowerLimits`. Keep both launch sources.
- In `readJobLocked`, check a per-job deadline under the existing lock before
  opening the file on ordinary polls. Bypass it for final reads. Share the
  idle decision for unchanged size and initial absence. Reset on growth.
  Preserve immediate removal on invalidation, including loss of a previously
  observed file. Compare each opened file with the previously observed file
  identity. Preserve activation gating, delivery serialization and offsets.
- Update the mixed-job limits test and cover resumed writes in
  `TestClaudeShellOutputFollowerResumesAfterSilence`.

## Out of scope

No new timers, provider negotiation, exit inference, restart recovery,
persistence or UI work. Readers belong to one adapter and cannot resume
across a restart. No separate pause, API or reassignment path exists.

## Acceptance

1. After an unchanged poll beyond 30 minutes, exit flushes unread bytes at
   the next stream offset once, before the ended observation.
2. Quiet streams check once a minute, resume normal polling on growth and
   leave active siblings unaffected. A late first write also works.
3. Unactivated jobs expire, the cap holds and clearing or finishing the
   last job stops the poller without stale delivery.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agentctl/server/adapter/transport/acp/claude_shell_output.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/claude_shell_output_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_tools.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_claude_terminal.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/claude_background_terminal_test.go",
    "apps/backend/cmd/mock-agent/claude_background_terminal_fixture.go",
    "apps/web/e2e/tests/task/claude-background-terminal-exit.helpers.ts",
    "apps/web/e2e/tests/task/claude-background-shell-output.spec.ts"
  ],
  "scenarios": [
    {
      "id": "exit-between-checks",
      "owner": "01-quiet-output",
      "ac": ["AC-AGENTS-BACKGROUND-WORK-010.10"],
      "setup": "Queue launch and consume start from a real file at offset zero.",
      "action": "Poll unchanged at minute 31, append done and send matching exit before another poll.",
      "expected": "One done chunk follows start at its byte length before the ended event.",
      "check": "Go ACP adapter stream test with injected clock and ordered event assertions",
      "surfaces": []
    },
    {
      "id": "resume-and-release",
      "owner": "01-quiet-output",
      "ac": ["AC-AGENTS-BACKGROUND-WORK-010.10"],
      "setup": "Mix activated quiet, active, missing and unactivated files at the job cap.",
      "action": "Poll across the idle boundary, append and create files, advance to the next check, then finish or clear.",
      "expected": "Only unactivated idle jobs expire. Quiet output resumes once, siblings progress, cleanup stops delivery and releases slots.",
      "check": "Go follower limits, resume and terminal replacement tests with race detection",
      "surfaces": []
    },
    {
      "id": "retained-output",
      "owner": "01-quiet-output",
      "ac": ["AC-AGENTS-BACKGROUND-WORK-010.10"],
      "setup": "Use the existing mock Claude bridge and gated terminal fixture.",
      "action": "Open desktop job detail while running, then release exit.",
      "expected": "Live output appears and remains available after completion.",
      "check": "Managed Chromium claude-background-shell-output.spec.ts",
      "surfaces": ["desktop/running", "desktop/ended"]
    }
  ]
}
```

## Verification

The highest risk is skipping the final read during backoff. Record the
first failing adapter assertion and passing event order with offsets.
Poll while unchanged before appending. Appending first refreshes lastGrowth
and misses the bug. Use the fixture's existing live and final strings.
For live recovery, check 29 and 30 minutes, a write before the next deadline,
delivery at the deadline and another write two seconds later. Verify no
replay on finish. In the limits case reject job 21, expire only the
unactivated set, finish the survivor and await poller shutdown. Also clear
a quiet job and verify a late finish emits nothing. Replace a previously
observed file during silence and verify both a quiet poll and a final read
reject it. Record race results,
build status and the live and ended viewer evidence for the scenarios above.

```bash
(cd apps/backend && go test -trimpath ./internal/agentctl/server/adapter/transport/acp -run '^TestClaudeBackgroundShellOutputStreamsFromLaunchFile$' -count=1)
(cd apps/backend && go test -trimpath -race ./internal/agentctl/server/adapter/transport/acp -run '^TestClaude(BackgroundShellOutput|ShellOutput|ShellTerminalLaunch|BackgroundTerminal)' -count=1)
make -C apps/backend build-agentctl
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/task/claude-background-shell-output.spec.ts)
git diff --check
```

## Files likely touched

- `apps/backend/internal/agentctl/server/adapter/transport/acp/claude_shell_output.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/claude_shell_output_test.go`

## Dependencies

None. The local browser check uses Chromium and the mock bridge.

## Risks

A missed exit keeps a slot. Check that repeated quiet ticks skip file access
and the cap still counts those jobs. Keep file validation on final reads.

## Parallelism

sequential

## Inputs

Use the linked design's Adapter flow and the active Claude output criterion.
Reuse the existing launch, clock and terminal fixtures.

## Results

On the working tree based on the revision below, the first Go command
failed before the repair on 0.109.0 and 0.113.0. The terminal tool update
arrived instead of the expected output event. The limits test found zero
survivors and the delayed file test timed out. After the repair all commands
in Verification passed. The managed runner used `--trace on` for captures.
The adapter and follower checks have no rendered surface.

PR fixup reproduced replacement during polling and exit, then verified
the file identity check with the focused race suite, agentctl build, and
managed Chromium. Catalog, specification lint, and documentation coverage
passed. File access failures still invalidate the follower when validation
cannot establish that it is reading the original file.

```json
[
  {
    "id": "exit-between-checks",
    "attempt": 1,
    "revision": "8d164879629a7424c5796ffc984b2edafde81a26",
    "digest": "fbe620a1116710d78b957356f4421409fa5641e6c0a6adda4954a785f12cad40",
    "observed": "The focused adapter test passed. Both bridge versions emitted final output at byte 12 after 31 silent minutes, before the ended tool update.",
    "evidence": [
      "~/.cache/kdev-control/runs/quiet6082/green.txt",
      "~/.cache/kdev-control/runs/quiet6082/red.txt"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/quiet6082/green.txt": "de6c7635ea786bc43ef3b8123b448e9e9830a2677a0331d7f1947f45efc86bd5",
      "~/.cache/kdev-control/runs/quiet6082/red.txt": "23f4e5b13074014c75e5d465dd16dd9b9e189718b2404514d680f12a8e01bfeb"
    }
  },
  {
    "id": "resume-and-release",
    "attempt": 1,
    "revision": "8d164879629a7424c5796ffc984b2edafde81a26",
    "digest": "fbe620a1116710d78b957356f4421409fa5641e6c0a6adda4954a785f12cad40",
    "observed": "Focused race suite passed for both launch paths, late creation, two-second recovery, independent sibling progress, the 20-job cap, unactivated expiry, clear and poller shutdown. Agentctl built successfully.",
    "evidence": [
      "~/.cache/kdev-control/runs/quiet6082/race.txt",
      "~/.cache/kdev-control/runs/quiet6082/build.txt"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/quiet6082/race.txt": "38ef7e0629dfaf3da7f1d3fde0715ed48eb6b80ed61d10bafb72034015229f41",
      "~/.cache/kdev-control/runs/quiet6082/build.txt": "ec435fbc444926449fa913e0d3d65645566a257c0d1540277983f2d4dcf60095"
    }
  },
  {
    "id": "retained-output",
    "attempt": 1,
    "revision": "8d164879629a7424c5796ffc984b2edafde81a26",
    "digest": "fbe620a1116710d78b957356f4421409fa5641e6c0a6adda4954a785f12cad40",
    "observed": "Managed Chromium passed. The mock job streamed progress, ended and retained the start and finish lines after reload in History. Captures show the open detail before reload.",
    "evidence": [
      "~/.cache/kdev-control/runs/quiet6082/browser.txt"
    ],
    "verdict": "pass",
    "review": {
      "desktop/running": {
        "capture": "~/.cache/kdev-control/runs/quiet6082/218.jpg",
        "simplicity_verdict": "pass",
        "simplicity": "Opening the running job shows progress without refreshing.",
        "visual_verdict": "pass",
        "visual": "The running badge and both output lines are visible above the fold."
      },
      "desktop/ended": {
        "capture": "~/.cache/kdev-control/runs/quiet6082/225.jpg",
        "simplicity_verdict": "pass",
        "simplicity": "Completion adds the final line to the same output view.",
        "visual_verdict": "pass",
        "visual": "The ended badge and all three lines are readable without overlap."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/quiet6082/browser.txt": "e21b255e77af91fe27c857e38784046970a1a825c91a29c2babe036a63d42e8b",
      "~/.cache/kdev-control/runs/quiet6082/218.jpg": "eaf9ab01028829a6f88fb136bbc630085bf752d4986f68a71197cef9fda19719",
      "~/.cache/kdev-control/runs/quiet6082/225.jpg": "57d2ef2c80438efb859add38b67d08ab530a15d831442db97e366095a4006e04"
    }
  },
  {
    "id": "exit-between-checks",
    "attempt": 2,
    "revision": "7d43134b788e094aa8e84bb88d2a983f01b05794",
    "digest": "22bff9cf72a724f0b6deccf09633a62b5af55eb684f726b439098c1baa822258",
    "observed": "The focused adapter test passed. Both bridge versions emitted final output at byte 12 after 31 silent minutes, before the ended tool update.",
    "evidence": [
      "~/.cache/kdev-control/runs/quiet6082/fixup-race.txt"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/quiet6082/fixup-race.txt": "9b29db3af8cfdc846a016c9ea916bc688958591d2ea070e072ea4d852b824059"
    },
    "resolution": "Validated the revised file identity check after PR review."
  },
  {
    "id": "resume-and-release",
    "attempt": 2,
    "revision": "7d43134b788e094aa8e84bb88d2a983f01b05794",
    "digest": "22bff9cf72a724f0b6deccf09633a62b5af55eb684f726b439098c1baa822258",
    "observed": "Both replacement cases failed before the correction and passed in the full focused race run. Agentctl built and documentation checks passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/quiet6082/replacement-red.txt",
      "~/.cache/kdev-control/runs/quiet6082/fixup-race.txt",
      "~/.cache/kdev-control/runs/quiet6082/fixup-build.txt",
      "~/.cache/kdev-control/runs/quiet6082/fixup-docs.txt",
      "~/.cache/kdev-control/runs/quiet6082/fixup-coverage.txt"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/quiet6082/replacement-red.txt": "1f816bd0c91fe074a4bcfaa6665ae6089f2366bc4438592e2ce361cf4c9fbc0b",
      "~/.cache/kdev-control/runs/quiet6082/fixup-race.txt": "9b29db3af8cfdc846a016c9ea916bc688958591d2ea070e072ea4d852b824059",
      "~/.cache/kdev-control/runs/quiet6082/fixup-build.txt": "019cbea1ad97c6413f30f89c09ec46bb5a7973e5398bfd1ae93ee1925d3ff67f",
      "~/.cache/kdev-control/runs/quiet6082/fixup-docs.txt": "59bace8ba65b2d1ac9dc9e02e42d7b885a27003181ee096e90173f74ef727002",
      "~/.cache/kdev-control/runs/quiet6082/fixup-coverage.txt": "15cd0baaf398b927b6cca34b787ed41f1de49ee03df85493bf70b2358ac528eb"
    },
    "resolution": "Validated the revised file identity check after PR review."
  },
  {
    "id": "retained-output",
    "attempt": 2,
    "revision": "7d43134b788e094aa8e84bb88d2a983f01b05794",
    "digest": "22bff9cf72a724f0b6deccf09633a62b5af55eb684f726b439098c1baa822258",
    "observed": "Managed Chromium passed. The viewer displayed live output and the final line remained visible in reopened History after reload.",
    "evidence": [
      "~/.cache/kdev-control/runs/quiet6082/fixup-browser.txt"
    ],
    "verdict": "pass",
    "review": {
      "desktop/running": {
        "capture": "~/.cache/kdev-control/runs/quiet6082/fixup-244.jpg",
        "simplicity_verdict": "pass",
        "simplicity": "Opening the running job shows progress without refreshing.",
        "visual_verdict": "pass",
        "visual": "The running badge and initial output are visible above the fold."
      },
      "desktop/ended": {
        "capture": "~/.cache/kdev-control/runs/quiet6082/fixup-324.jpg",
        "simplicity_verdict": "pass",
        "simplicity": "Reopening the job in History shows the final line after reload.",
        "visual_verdict": "pass",
        "visual": "The ended badge and all three lines are readable without overlap."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/quiet6082/fixup-browser.txt": "f2dea6539ef3be54dfaabbc569558f07a4bdbe89611a0e956ee4e78907d6429a",
      "~/.cache/kdev-control/runs/quiet6082/fixup-244.jpg": "4f7182efbf817fb61c69a448fd2e72e2320370cf7fbcfd3d7bf64d16fb655a3f",
      "~/.cache/kdev-control/runs/quiet6082/fixup-324.jpg": "bd825ac7fe86ea5bc707691c873d2df70404fb93971db5d0bd372e56fc49ee09"
    },
    "resolution": "Validated the revised file identity check after PR review."
  }
]
```
