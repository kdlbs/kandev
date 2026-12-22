---
created: 2026-12-19
status: implemented
requirements:
  - REQ-COSTS-CONVERSATION-USAGE-005
  - REQ-COSTS-CONVERSATION-USAGE-006
system_design:
  - ../../specs/costs/system-design/conversation-usage.md
legacy_specs: []
---

# Implementation Plan: Live usage recovery

## Overview

Deliver [#6007](https://github.com/kdlbs/kandev/issues/6007) in one core PR
from feature/fix-live-usage-accou-j3v to main. Costs owns the accepted event
and projections. Extend [requirements](../../specs/costs/requirements/conversation-usage.md)
and [design](../../specs/costs/system-design/conversation-usage.md) together.
Prove the commit boundary first, then provider handling, Office, operator recovery
and integrated readback. Keep the same branch through independent review and QA.

## Scope

Include both transports, child and workflow attribution, failures, budgets,
bounded audit, reviewed repair, reversal and operational docs. Exclude product UI
changes, invoices, quota routing, plugin changes, forced imports, merge and release.
No permanent transcript retention. Only isolated disposable data and simulated
providers. Never point verification at a running install, personal provider
directory, actual budget or paid model.

## Analysis evidence

Main b5d683e292bd matched the checkout on 2026-12-19. Issue last updated
2026-12-18 22:30 UTC with no comments. [Core #5987](https://github.com/kdlbs/kandev/pull/5987)
merged at 22:42 UTC. Its sealed retained ownership publication and partial Stats
pricing and [Session Cost #22](https://github.com/kdlbs/kandev-plugin-session-cost/pull/22)
at 5a575f8 address overlapping transcript claims. Neither establishes native
response coverage. Preserve [import](../../specs/costs/system-design/usage-history-import.md)
and [claim selection](../../specs/costs/system-design/codex-usage-ownership.md).

Temporary Go overlays in internal/agentctl/server/adapter/transport ran
`go test -trimpath -overlay=$d/o.json -run TestProbe6007 -v ./acp ./codexappserver`.
The overlay is disposable. Recreate these calls in the specified permanent tests
during implementation. These were handler probes, without a provider, bus or DB.

- Call recordUsageAndMaxSize then consumeUsageDeltaWithPresence for each USD
  reading (see Task 02). Replacing the tracker with an empty adapter and calling
  consumeUsageBaselineLocked before turns 2 and 5 reproduced both excess charges.
  - Six samples yielded 47628 units versus 21332 with continuous state.
  - Two samples yielded 6096 versus 3417.
  - A continuous 2,1,2 USD sequence yielded 20000,0,10000. Load completion
  consumes replay, new session transition retains only creation telemetry and
  prompt completion consumes the local delta. No proof of a restart in production.
- In NewAdapter with thread s call handleTokenUsageNotification with total and
  input 100 for old, beginProviderTurn for new, update new to 140 and finalize.
  The control emitted 40 input tokens.
  - Omitting the prior snapshot yielded no event.
  - Finalizing before the new snapshot yielded one zero event.
  - Inserting old=110 after new yielded 10.
  - A negative raw input before new suppressed fallback.


  usage.go marks response and fallback before normalization. Thread cache lacks
  a final turn discriminator. These failures have distinct signatures.
- The reported runtime and transport are unknown. The native descriptor floor
  is 0.172.0. The supplied 0.167.0 schema observation cannot establish runtime
  absence of internal rawResponse/completed. Trace adapter.go dispatch of both
  methods and capture only sanitized stage counts. No inferred rename.
- resolveNativeUsageObservation can select a later active turn or return without
  one. nativeUsageEventIDFor includes session and response or source, so keys
  alone cannot arbitrate modes. Check delayed child generation before dispatch.
  Check publish errors, mirrored decode, validateStage, writer admission,
  buildRow, transaction and Office separately. These are inspection leads,
  not verified explanations of the incident.

## Technical approach

Follow the [decision](../../decisions/2026-12-19-accepted-usage.md). Add typed
staging, scoped counter and turn state, receipts and Office delivery at
task/repository/sqlite/usage_events.go. Extend the single writer and shared
pricing. Keep the existing bus subscriber nonblocking by staging upstream.
Use an effective correction projection over immutable rows. Reuse scoped
ownership admission, native retention and usage invalidation. Do not initialize
a second calculator from plugin totals.

| Provider and transport | Identity and measurement | Proof and unsupported case |
| --- | --- | --- |
| OpenCode ACP | Account, thread, epoch, currency and absolute USD | 02 replay and missing anchor gap |
| Codex app-server | Native root or child turn and response or final total | 03 ordering and no verified endpoint gap |
| codex-acp | Bound prompt and last request | 03 partial estimate only |
| Other incremental agents | Existing prompt key and delta | 02 unchanged increment, reject unknown modes |
| Session Cost preview | Authorized binding, source claim and coverage | 06 selected Stats source, unavailable remains partial |

## Decisions

2026-12-19 initial user scope applies to all orders. No requirement changes.
The proposed accepted-usage ADR is recorded as accepted on 2026-12-19 for this
implementation. Preserve separate runtime and history flags. The proposed operator interface
uses a local command with explicit scope and digest. No new public service.

Before implementation record acceptance of the proposed ADR in the design
handoff decision and update its status. A plan readiness check does not imply
acceptance. Keep the decision discoverable via the static decision catalog.
Run orders 01 through 06 sequentially on this branch. Orders 02, 03 and 04
share writer and repository files. Their separate waves give the integration
order without adding artificial start dependencies. Revalidate earlier receipts
after shared inputs change.

2026-12-19 Analysis review clarified verification and ownership without changing
criteria. The operator command builds from matching source only. GitHub resolved
[the preview tag](https://github.com/kdlbs/kandev-plugin-session-cost/tree/v0.11.0-preview.1)
to 5a575f8f93813bee0ef61ef0f5d9102f23ccfc36. Verify the loaded artifact separately.

## Tests

Each order's scenario block maps criteria to named test methods, input files
and commands. Capture focused failing behavior before fixes. Require actual
executed cases on both stores, including previous stable fixtures and current
pre-change schema. No credit for skipped PostgreSQL tests. Use only a newly
provisioned test DSN. Keep evidence private under ~/.cache/kdev-control/runs/.
Add every concrete migration, fixture and changed dependency to inputs before
proof. Recheck stale scenarios. No later CI substitution assumed.

## E2E tests

Order 06 owns AC-COSTS-CONVERSATION-USAGE-005.5 and integrated recovery
readback on chromium and mobile-chrome. Use existing layouts and disclosures.
No rendering changes or preview required. Include sanitized desktop and phone
captures of loading, partial pricing and refreshed totals, simplicity and
visual quality findings. AC-COSTS-CONVERSATION-USAGE-005.4 (01 and 04) and
AC-COSTS-CONVERSATION-USAGE-006.2 (05) are integration rechecks in 06.
Verify pending Office delivery in structured logs. The existing usage display
has no delivery indicator. For manual Test use
scripts/dev-isolated with synthetic profiles and temporary storage only.

## Work orders

- [x] [Task 01: Durable admission and atomic acceptance](task-01-acceptance.md)
- [x] [Task 02: OpenCode cumulative spend across adapters](task-02-counters.md)
- [x] [Task 03: Codex turn coverage and late ownership](task-03-native.md)
- [x] [Task 04: Office projection and budget recovery](task-04-office.md)
- [x] [Task 05: Read-only audit and reversible correction](task-05-repair.md)
- [x] [Task 06: Source selection and workflow readback](task-06-projections.md)

## Verification results

Orders 01-06 passed their focused local Go commands on this branch, including
the SQLite and disposable PostgreSQL upgrade/recovery paths, `sqlguard`,
operator command build, specification and public docs validation. Reviewer
round-2 adversarial boundary, replay, unproved-amount and ACP identity tests
passed. Order 06 passed the integrated workflow/preview/import/reconcile/Office/
Stats repository test on SQLite and PostgreSQL 16. Simulated Playwright journeys
capture loading, partial pricing and refreshed desktop/phone visuals with
synthetic routes; separate real host Playwright journeys verify a committed
mock-agent `/with-usage` turn, live invalidation, reload totals and the existing
real plugin/Stats retention flow without route substitution. Preserve red and
green evidence in the owning orders. Link #6007 and disclose fixture limitations,
migration, backup and undo risks in the single PR.

Continuation QA installed Session Cost 0.11.0-preview.1 from commit 5a575f8
in the isolated backend. The preview initially doubled the Stats total from
150 to 300 after its import published. One native event and one imported
aggregate had different selection work keys for the same transcript. The
corrected host showed 150 in each tested Stats view after two completed
reconciliation passes. The native session still contained one event. The
browser exercised a real plugin and real persistence with a synthetic
Codex protocol stream and rollout. No provider billing was exercised.
Existing preview aggregates get the corrected grouping when an optional
ownership reconciliation republishes their retained claims.

The Codex regressions cover late predecessor updates before and after the
successor completes, independent proof of the successor's start balance,
redacted late-boundary diagnostics, active prompt state and wire integer
precision. After adapter replacement, a delayed response with only native
identity uses the persisted binding or enters bounded recovery. It cannot
inherit the current prompt's model, generation or conversation turn. The
repair recheck covers conflicting identities, invented
token changes, overlapping cumulative windows and Office delivery after
an attribution correction.

## Risks

Unknown account scope, absent finality or legacy bindings can leave unavoidable gaps. An old binary may ignore correction overlays or pending Office delivery. Quiesce writes and restore a matching backup for downgrade. Review stale deliveries and erased scopes before any replay.

## Execution notes

Lifecycle manager_events.go already resolves usage by prompt generation when
available. The completed-execution guard in event_handlers_streaming.go records
subagent context and lets usage continue. Exercise both through actual dispatch,
including generation zero, stale resume rejection and a lost generation map.
Preserve existing child routing, verify the origin before context recording and
never reopen a completed session. Keep legacy v1 validation for exact responses
and estimated fallback. Track partial turn coverage separately from individual
response validity. Preserve cache-write price suppression.

Use test file paths in the orders relative to apps/backend/internal for Go.
Order 01 pairs TestWriter_EndToEnd_LiveAcceptance in task/usage/writer_integration_test.go
with TestPreviousStableUpgrade_LiveAcceptance in persistence/storeconformance/upgrade_test.go.
Order 02 puts TestOpenCodeCounterRecovery in the ACP load_burst_test.go and
TestWriter_EndToEnd_CounterBoundaries in task/usage/writer_integration_test.go.
Order 03 pairs TestNativeUsageRecovery in codexappserver/usage_test.go with
TestNativeUsageRecoveryOwnership in orchestrator/native_usage_recovery_test.go.
Order 04 uses office/service/usage_recovery_test.go for TestOfficeUsageRecovery.
Order 05 uses costs/reconcile/reconciliation_test.go for TestUsageAuditReadOnly and
TestUsageRepairRecovery. Order 06 uses analytics/repository/sqlite/live_usage_recovery_test.go
for TestLiveUsageSourceSelection and the two named browser journeys. Each new
Go selector must produce a matching RUN line and a passing assertion on the
intended store. Preserve existing tests that exercise the same paths.
