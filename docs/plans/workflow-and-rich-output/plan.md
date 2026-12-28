---
created: 2026-12-27
status: done
requirements:
  - REQ-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-001
  - REQ-AGENTS-RICH-OUTPUT-PUBLICATION-001
system_design:
  - ../../specs/tasks/system-design/workflow-explicit-completion-signal.md
  - ../../specs/agents/system-design/rich-output-publication.md
legacy_specs: []
---

# Implementation plan for workflow guidance and rich output

## Overview

Manual Analysis should end with an answer. Accepted presentations should
appear once even when the provider reports no tool activity. All three
orders can start independently. The third can finish only after order 02 verifies the activity
contract so an echo can never add a second card.

## Scope

- [Completion requirements](../../specs/tasks/requirements/workflow-explicit-completion-signal.md) .7 to .9
  cover step identity, effective completion policy, discovery wording, settings and the manual journey.
- [Publication requirements](../../specs/agents/requirements/rich-output-publication.md) .1 to .6
  cover admission, identity, replay and visible recovery.
- Exclude automatic workflow reconfiguration, private log backfill, screenshot
  storage, new providers and catalog changes. Publication of a PR is deferred
  to a separately authorized step.

## Decisions

2026-12-27. The user requested explicit step and policy context after reviewing
the Feature workflow. Task 01 previously required conditional signaling only.
AC-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-001.9 adds prompt content and
refresh behavior so the agent knows who advances the step. Run manual, gated
and policy-context together on Task and Office. No prior implementation proof
exists. The settings and rich-output scope is unchanged.

2026-12-27. Following peer review of the approved planning scope, the package
owner clarified these contracts before implementation. No prior runs exist.

- Task 01 (.7 to .9, manual, gated, policy-context, repair-owner, settings).
  Refresh a dispatch-only block for the actual recipient after routing. A
  saved flag alone cannot establish reachability or authority. Keep .3
  configuration-only so existing callers retain their response contract.
- Task 02 (.4, update-first and isolation). Export the ACP interpreter to its
  existing v2 importer. Verify the inventory against Registry.LoadDefaults.
- Task 03 (.1 to .6, commit, reject, ordering, rollout and replay). Replace
  connection-based retry identity with an internal invocation ID. New client
  submissions cannot reliably be distinguished from intentional repeats.
  Recover lost replies from history. Use ordered journal admission and verified
  projection before success. Mark the publishing tool as writing chat.

2026-12-27. PR review identified that a rolled-back backend could acknowledge
an agentctl event while dropping its rich-output field. Each publication now
probes the connected backend for receipt support before journal admission and
fails closed when the capability is unknown. A backend rollback must also stop
new publications and drain in-flight calls through a compatible backend.

2026-12-27. Implementation decisions for Task 03 (.1, .2, .5 and .6).

- Negotiate `rich-output-publication-v1` on the create-instance request.
  The running helper owns this decision. Its immutable launch configuration
  survives a backend reconnect. Persist the publication and echo markers on
  their respective journal entries and messages. That gives replay the
  original decision even if the current backend has different capabilities.
  This avoids a second mutable mode on a turn shared by several dispatches.
- Use the existing canonical conversation transaction to order text and cards.
  Flush the coalescer at publication. The canonical path has already written
  the text, so it must skip the separate legacy text writer. If a provider
  continues the same message ID, scope subsequent chunks to the publication
  within that submission. Keep subagent IDs independent.
- Resolve the active submission or session continuation before file access and recheck at
  journal admission. Keep the opaque invocation UUID on the journal entry
  and validate session, turn and stream ownership on projection and receipt.

2026-12-27. Implementation review clarified the dispatch and publication tests.
Slash commands bypass conversational guidance. Retry identity excludes only
the generated prefix. Signal eligibility affects instructions and Settings.
The existing turn-end gate still controls plan mode cleanup. A continuation
uses the execution session with a generation fence and stored turn evidence.
Cumulative replacements preserve the text already shown before a card.
Task browser checks exercise the local MCP path. Office handler tests exercise
publication and CSV resolution separately from browser tests of seeded rows.

2026-12-27. PR fixup added a projection version marker to the authenticated
agentctl delivery protocol. Current backend clients send
`X-Kandev-Rich-Output-Projection: 1` on WebSocket and durable HTTP delivery.
A publication-enabled helper rejects missing or unsupported markers with 409
before it reads or acknowledges journal entries. This keeps cards recoverable
across a backend rollback; an enabled execution waits for a compatible backend
instead of changing to legacy echo mode. The authoritative contract and wire
details are in the rich-output requirement, design and ADR.

2026-12-27. The reviewed stale-steering-guidance race remains deferred. The
guidance resolver reads workflow and session stores; moving those reads inside
`promptLifecycleMu` would break the lifecycle lock-order invariant. The
workflow completion handler revalidates the live state before admitting a
signal, so stale text cannot authorize a transition. A future dispatch-boundary
revision token or equivalent cached workflow revision is needed to eliminate a
single stale instruction without reading stores under the lifecycle lock.

2026-12-28. PR fixup aligned guidance with the existing turn-completion gate:
when `auto_advance_requires_signal` gates `disable_plan_mode` and no move target
is reachable, the verified owner still receives a signal instruction, with no
claim that the task will advance. A committed successor event resumes output and
rich-output publication without settling the failed submission, and an unbound
failure can be settled by its matching terminal. The delivery-origin fence stays
closed for the rest of that forwarding loop. Empty replacement snapshots do not
insert missing post-card transcript rows, and existing rows remain clearable.
Slash command detection matches a command token so an absolute path prompt
keeps workflow and resume context. The count-only rich-output boundary may trim
new text after a genuine correction until the frozen prefix count is restored.

## Agent prompt examples

Use the current workflow configuration. These examples describe the generated
section for eligible owners in Feature. After a Backlog turn-start move
the arriving prompt already says Analysis. In Review, the implementer gets
"Another session owns this step. Do not signal completion." Event-only
workflows name the trigger instead of telling users to move manually.

| Current step | Effective policy | Example instruction                                                                                  |
| ------------ | ---------------- | ---------------------------------------------------------------------------------------------------- |
| Backlog      | Automatic        | The engine evaluates movement. Do not call `step_complete_kandev`.                                   |
| Analysis     | Manual           | Answer the user and wait for them to advance. Do not call `step_complete_kandev`.                    |
| Implement    | Explicit signal  | When all requirements pass, call `step_complete_kandev` last. The configured destination is Open PR. |
| Open PR      | Explicit signal  | Signal last after publication checks. The configured destination is Review & QA.                     |
| Review & QA  | Explicit signal  | Signal last after approval. The configured destination is Delivery.                                  |
| Delivery     | Explicit signal  | Signal last after delivery checks. The configured destination is Done.                               |
| Done         | Final            | No further transition is configured. Do not call `step_complete_kandev`.                             |

Only step identity, policy, ownership, conditions and unambiguous routing facts
are generated. Specific work and proof requirements come from the step prompt.

## Technical approach

Resolve ordered targets, conditions and session authority after admission.
Refresh the outbound copy in SessionManager.callAgentctlPrompt. Keep
AdvancesOnTurnComplete for configuration-only reporting. Keep stable registration and conditional wording in mcp/server/server.go.
Settings reflect draft eligibility. See the [workflow design](../../specs/tasks/system-design/workflow-explicit-completion-signal.md).

Codex opening updates with an MCP marker were recorded as empty shells on
ACP v2 despite the earlier ACP v1 fix. Reuse typed evidence before execute
fallback in acp/adapter_tools.go and acpv2/tools.go. Share only the verified
call representation with native transports. Exercise these cases in order 02.

| Provider and transport                                | Evidence                                           | Expected result and proof                                                        |
| ----------------------------------------------------- | -------------------------------------------------- | -------------------------------------------------------------------------------- |
| Codex ACP v1 and v2                                   | Marked server, tool and arguments, update first    | Same MCP payload after result-only frame in both adapters                        |
| Codex app-server when enabled                         | Typed MCP items where emitted                      | Same normalized fields, no provider echo required                                |
| Antigravity ACP                                       | Session-verified server wrapper                    | Trusted promotion and mismatched session control                                 |
| Cursor and Grok ACP                                   | Provider identifier, name and arguments            | Preserve split updates and reject incomplete claims                              |
| Claude, Copilot, OpenCode and other configured agents | Existing verified dialect evidence where available | Replay supported shapes, otherwise ordinary activity and server-only publication |

Inventory enabled provider and transport pairs against the registry in the
conformance test. Require a fixture or an explicit no-echo case for every pair.
Unsupported input stays ordinary activity. Fixtures prove projection, not
vendor availability. Use real local built-in calls for publication, with no
external credentials. Do not copy raw user logs.

Follow the [publication design](../../specs/agents/system-design/rich-output-publication.md) and [ADR](../../decisions/2026-12-27-rich-output-publication.md).
Keep the existing message table and renderer. Bind ownership per execution,
append through agentctl ordered delivery, confirm the completed tool_call
via the backend receipt action and retain echo activity separately. New bindings
require negotiated support. Older remote and in-flight bindings retain echo
delivery. Client reconnect recovers history without reissuing the call. Exercise both supported database engines before closing the write
path. Use the existing repository database harness with an isolated PostgreSQL
test database where required. No broad CI result substitutes for local checks.

## ASCII UI preview

### UI-01 Workflow settings, Analysis

```text
Desktop   [Agent signal (inactive)]   [Stay here v]
Phone     [Agent signal (inactive)]
          [Stay here v]
Restored  [Agent signal v]            [Next step v]
```

For .7 and .8, keep destination editable, indicate inactivity in text and
restore the saved trigger when eligible. Keep the manual action in the task
composer. On phone stack controls in the existing scrolling settings sheet.

### UI-02 Task and Office chat, accepted screenshot

```text
Before    [Terminal >]
Desktop   Sign-in changes
          [Desktop screenshot]
          [Phone screenshot]
Phone     Sign-in changes
          [Desktop screenshot]
          [Phone screenshot]
Recovery  [Preview unavailable] [Open]
          [Next working preview]
```

For .1 to .3 and .5, preserve a standalone composition in transcript order and the
existing viewer, disclosure preference and keyboard access. The transcript
scrolls. A vertical Stack stays vertical on both devices. Pending activity stays compact and
failed calls retain the existing error trigger for .4.

The state, order and controls are required. Wording and spacing are illustrative.
Keep current tokens and localize new text. The linked orders name exact checks.

## Tests

- .7 to .9 in tasks use models_test.go TestWorkflowStepAdvancesOnTurnComplete,
  completion_guidance_test.go TestCompletionGuidance, sysprompt/completion_policy_test.go TestCompletionPolicyContext and workflow-step-rules.test.ts.
- .4 in agents uses TestMCPConformance in mcp_conformance_test.go and
  codex_mcp_update_first_test.go TestCodexMCPUpdateFirstRichOutput.
- .1 and .2 in agents use TestRichOutputPublicationReceipt and TestRichOutputPublicationCSV
  in server/rich_output_publication_test.go, handler receipt tests in
  handlers/rich_output_test.go and TestRichOutputPublication in message_rich_output_test.go. .3 and .4 include
  kandev-tool-message-rich-output.test.tsx and browser checks.
- .5 and .6 use TestRichOutputPublicationOrdering and TestRichOutputPublicationRollout
  in process/rich_output_test.go and lifecycle/rich_output_test.go plus the
  canonical projection tests in message_rich_output_test.go.

## E2E tests

Run chromium and mobile-chrome with their matching default and mobile-prefixed
specs under apps/web/e2e/tests. Workflow .7 and .8 use workflow/completion-guidance.spec.ts.
Publication .1, .3, .4 and .5 use chat/codex-rich-output.spec.ts. Extend the mock
agent to invoke the actual built-in server. Check DOM count, persisted message
identity and screenshots at the states listed in each order. Start with the
missing-echo case before testing duplicates. Keep evidence private.

## Work orders

- [x] [Task 01: Align completion instructions with automatic moves](task-01-completion.md)
- [x] [Task 02: Preserve MCP activity across transports](task-02-transport.md)
- [x] [Task 03: Publish one durable presentation per invocation](task-03-publication.md)

## Verification results

Implementation review reruns passed for ordinary and steered commands,
retry identity, stored owner routing, signal-gated cleanup, guarded moves,
provider conformance, simultaneous publication, CSV snapshots, stop-time
echoes, replacement snapshots and interrupted projection on both databases.
The initial continuation receipt test lacked a committed owner. The rerun
used the routed fixture and rejected a changed ownership epoch. The focused
Settings and renderer rerun passed 32 tests. Earlier visual checks below
were reused for the unchanged browser views.

The focused workflow, transport, MCP and journal tests passed, including
canonical projection on SQLite and PostgreSQL. The initial workflow run
caught two stale discovery expectations. Both passed on targeted reruns.
All 88 focused frontend tests, type checking and changed-file lint passed.

Desktop and phone Chromium each passed five scenarios. Task used a local
mock provider with the built-in MCP endpoint. Office used seeded publication
and legacy rows to check the embedded transcript independently. Visual review
caught a narrow Office phone column despite the original passing count
assertion. Moving properties below the transcript and checking card width
fixed the issue. No external provider credentials were used. Tests exercised
journal replay and capability selection locally, without a live remote upgrade
or a production restart. See each order for the retained logs and captures.

## Risks

A generic tool description may override a manual workflow prompt. A client
may reuse RPC IDs after reconnect. A delayed echo may arrive before the write
is visible. Keep receipt scope, provenance and rollout compatibility explicit.
Historical messages missing their original payload cannot be recovered by this change.

PR fixup on `0e216a0` reran the five current review findings. The Settings tests passed 22 cases, TypeScript typecheck passed, and the managed desktop and phone E2E runs passed four tests each. The focused workflow, transport and publication Go suites, changed-file lint, documentation validation and specification lint passed.

The PR base advanced from `d5a7ec6` to `783459c`. I checked PR head `fafa46c` against merge base `139a239`; the only overlapping changed path was a comment-only overlap. The current base and synthetic merge tree `40de135` / commit `356f093` both passed the backendapp compile test. This did not require a rebase.
