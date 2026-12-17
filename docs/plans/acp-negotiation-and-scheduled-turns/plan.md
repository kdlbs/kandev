---
created: 2026-12-15
status: implemented
requirements:
  - REQ-AGENTS-ACP-V2-001
  - REQ-AGENTS-OPENCODE-PLUGIN-005
  - REQ-AGENTS-BACKGROUND-WORK-008
  - REQ-AGENTS-OPENCODE-PLUGIN-002
system_design:
  - ../../specs/agents/system-design/acp-v2-preview.md
  - ../../specs/agents/system-design/opencode-kandev-plugin.md
  - ../../specs/agents/system-design/background-work-opencode.md
legacy_specs: []
---

# Implementation Plan: ACP negotiation and OpenCode scheduled turns

## Overview

Deliver both changes in one PR. Establish the final connection first so that the plugin binds to the surviving launch. Scheduled activity must work even when OpenCode selects v1.

## Scope

Local structured ACP task chat and OpenCode root automations are in scope. Keep existing rollout flags, executor and authentication boundaries. Exclude new schedulers, running PR fixes, detached shell streaming and historical imports.

## Technical approach

Change canLaunchACPV2 in lifecycle/acp_preview.go and reuse process.InitializeAdapter. Extend the plugin behavior registry and agentctl host with the scoped producer in the [plugin design](../../specs/agents/system-design/opencode-kandev-plugin.md). Feed the existing journal and automatic turn projection. Reuse the chat UI and current storage.

| Provider and transport | Evidence and selection | Unsupported case |
| --- | --- | --- |
| Local ACP including Claude, Codex and custom binaries | Valid v2 info and selection in handshake tests | One fresh v1 connection on confirmed legacy reply |
| OpenCode 2.5.1 ACP | Probe selected v1. Confirm packaged fallback and plugin reactivation | Ambiguous handshake fails launch |
| OpenCode automation over either version | Verified root run and ordered events from one producer | Keep normal chat and disclose missing continuity |
| Other executors or non-ACP | Existing launch tests | Unchanged |

## ASCII UI preview

Scheduled run in the existing desktop and phone conversation (AC-AGENTS-OPENCODE-PLUGIN-005.1 and .2). Both use the current responsive layout and localized states.

~~~text
Desktop                               Phone
[Session   Running]                   [Session   Running]
  Tool   Check review threads           Tool   Check review
  Assistant   Checking CI…                     threads
[Draft                 Queue]           Checking CI…
                                      [Draft       Queue]
~~~

After completion retain output and restore normal input. A failed or interrupted run shows its existing terminal state. Keep drafts and focus on reconnect and expose uncertainty while activity is unverified.

## Tests

- ACP-V2-001.2 and .3 use lifecycle/acp_preview_test.go (TestLocalACPSelection) and process/acp_preview_test.go (TestLegacyRestart).
- OPENCODE-PLUGIN-002.4 and 005.1 use adapter/e2e/opencode_plugin_test.go (TestOpenCodePluginScheduledTurn) with isolated runtime and deterministic model replies.
- BACKGROUND-WORK-008.2 through .5 and OPENCODE-PLUGIN-005.2 use process/opencode_scheduled_test.go (TestScheduledTurnOwnership) with queue races, loss and durable replay.

## E2E tests

Exercise OPENCODE-PLUGIN-005.1 and .2 and BACKGROUND-WORK-008.3 in tests/task/opencode-scheduled-turn.spec.ts on chromium and mobile-chrome. Seed the native event producer behind a test fixture and observe actual task state, chat and queue after reload.

## Work orders

- [x] [Task 01: Negotiate ACP on local task connections](task-01-negotiate.md)
- [x] [Task 02: Observe OpenCode scheduled runs in chat](task-02-scheduled-turns.md)

## Verification results

- CI follow-up covered stop ordering under prompt lock contention, decoded
  bootstrap paths and closing the journal before simulating storage loss.
  Focused tests passed in seven Go packages, including the SQLite writer
  admission case, and changed-package Go lint reported no issues.
  Windows confirmation and the full CI run remain remote checks.
- Chromium preview feedback passed after waiting for the image dialog to
  close before sending the queued-turn fixture through the send button.
  Mobile list previews passed after measuring settled drawer bounds in both
  themes. Both drawers retained the 75% height limit and 8px insets.

- Local ACP selection now admits every eligible structured ACP task launch
  with ordinary local credentials without version, agent ID, or native-binary
  gates. The chosen executable stays unchanged. One fresh v1 fallback replaces
  the launch-scoped OpenCode plugin lease and retires the first bootstrap.
- Targeted ACP selection/fallback, scheduled-turn lifecycle, adapter, API,
  orchestrator, journal, and process/opencodeplugin/acpv2/acp package suites
  passed. The binding-recovery host/config/journal and peer reproduction logs
  are part of the retained evidence.
- Reviewer corrections are covered through real lifecycle and adapter paths.
  Scheduled failure and interruption outcomes persist once before queued input
  drains, including interruption reason propagation. Foreground prompt admission
  and scheduled ownership serialize before RUNNING projection and retry after
  release; terminals fence against successors; stable identities dedupe restart
  replay. Observation gaps are admitted as scheduled uncertainty, disclosed,
  and preserve queued input without automatic drain.
- Scheduled terminal error and interruption reason strings are bounded to the
  host UTF-8 byte limits in the plugin, with multibyte regression coverage and
  matching Go admission boundary tests.
- Scheduled plugin binding and ownership now exist on both ACP v1 and negotiated
  ACP v2 adapters. The v2 path binds the root session generation after session
  setup or replacement, blocks foreground prompt admission while scheduled
  ownership is active, fences stale successors, and suppresses duplicate
  unsolicited root ACP transcript frames while the scoped plugin owns a run.
- Partial restart recovery uses durable journal operation evidence plus the live
  ownership guard. Replaying a committed start restores ownership only for a
  verified open run, never reopening terminal runs or taking over a foreground
  successor. Missing start replay records one explicit uncertainty observation
  before settling suffixes as uncertain, including the terminal outcome.
- Review corrections verify that backend adoption restores a scheduled owner
  from ACK-pruned durable operation evidence before replay, including an
  unprojected terminal, while preserving active foreground prompts and projected
  terminal fences. The plugin keeps delivery state after native completion,
  holds the terminal until earlier observations settle, emits uncertainty before
  the terminal when a part is rejected, and keeps later native runs ordered
  behind a deferred terminal. Follow-up corrections release scheduled waits on
  stop, cancellation escalation, and context loss with refusal preservation;
  fence foreground until scheduled readiness publishes; retain terminal
  delivery state for uncertainty on loss; prevent in-flight outbox eviction;
  keep pending inbox attributions; require durable scheduled storage; restore
  base plugin configuration on failed fallback; avoid stop waiting on recovery
  persistence; and serialize scheduled completion across subscriptions without
  completing a foreground turn. The embedded artifact SHA-256 is
  `6e687440d0b435fb165efb6fb502a10be1fb1c5594931f7b0ca5bc8b0cc7a13b`.
- Binding after loss reconciles durable open runs through the real host/config
  path and journal. The behavior reconstructs bounded ordering state for open
  runs so matching attributed suffixes and terminals settle once as uncertain,
  while terminals for unknown runs still fail without durable open evidence.
  Both the process binding path and the plugin config path emit the same stable
  uncertainty observation even when no native event arrives, preserving queued
  input without assigning unverified native executions to a run.
- Bounded per-operation state is persisted independently of acknowledged event
  history, scoped to its stream and bounded per stream. Acknowledgement pruning
  retains started, uncertainty, terminal and recovery-ordering evidence across
  live terminals, restart/rebinding, uncertainty settlement and finished
  replay. Idle rollover moves operation state and abandoned successor streams
  remove it; foreign/unproven terminals remain rejected and event pruning is
  unchanged.
- The plugin package typecheck, 46 unit tests, opt-in conformance against
  packaged OpenCode 2.2.0, and artifact check passed. The generated artifact
  SHA-256 is
  `6e687440d0b435fb165efb6fb502a10be1fb1c5594931f7b0ca5bc8b0cc7a13b`.
- Isolated real OpenCode tests passed: packaged shell outcomes on 2.2.0 and
  2.4.2, plus the attributed scheduled turn on 2.5.1 through the v1 fallback.
  The negotiated ACP v2 scheduled path is exercised separately through the v2
  adapter wire fixture.
- Chromium and mobile-chrome Playwright tests for
  `tests/task/opencode-scheduled-turn.spec.ts` passed with reviewed desktop and
  phone captures. The fixture exercised active turn state, tool and assistant
  output, preserved draft, one queued user send, reload history, failure
  settlement, and unchanged workflow placement.
- `node scripts/validate-public-docs.mjs`,
  `python3 scripts/list-docs.py validate`, and
  `python3 scripts/lint-spec-files.py --all` passed.
- `python3 scripts/plan.py validate docs/plans/acp-negotiation-and-scheduled-turns`
  passed for both work orders with current digests and hashed evidence.
- `golangci-lint run <changed-go-packages> --new-from-rev=b7a5e61ec051 --timeout=10m`
  reported 0 issues.

## Risks

A fresh process can invalidate callback credentials. Native event subscriptions may lack automation attribution. Require real runtime evidence before activating the behavior and report any unsupported capability.
