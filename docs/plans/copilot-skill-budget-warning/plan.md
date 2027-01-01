---
created: 2026-12-09
status: done
requirements:
  - REQ-AGENTS-ACP-SESSION-EVENTS-009
system_design:
  - ../../specs/agents/system-design/acp-session-events.md
legacy_specs: []
---

# Fix plan for repeated Copilot skill prompt budget warnings

## Overview

Show one status row per Copilot session when the skill prompt budget is exceeded.
Route the provider warning and its paired text before assistant turn processing.
The row keeps its original position and shows the latest reported details.
[GitHub issue #5799](https://github.com/kdlbs/kandev/issues/5799)

The Agents system owns this fix because its ACP adapter interprets provider
events. Session delivery stores the warning, and chat renders that session data.
[Requirement 009](../../specs/agents/requirements/acp-session-events.md#req-agents-acp-session-events-009-copilot-skill-prompt-budget-warnings)
[System design](../../specs/agents/system-design/acp-session-events.md#copilot-skill-prompt-budget-warnings)

The [provider session notice plan](../provider-session-notices/plan.md)
uses this implemented warning behavior as the baseline for the shared path.

## Evidence

- On the affected 1.0.123 session, the issue reports one startup warning and
  four idle repeats. Each idle repeat followed an available command update.
  The reported SQLite history includes one warning-only turn per idle repeat.
- An offline probe of the official Linux x64 build of 1.0.123 reproduced the
  pair at startup. The native `session.warning` came immediately before the
  ID-less assistant text. Both arrived before the `session/new` response.
  The two frames carried the same native session ID.
  [Copilot CLI 1.0.123](https://github.com/github/copilot-cli/releases/tag/v1.0.123)
- Fresh probes with budgets of 100 and 450 characters reported 4 of 4 and 3 of 4
  skills affected. The native data contained `warningType` and `message`.
  The echo matched `Warning: ` plus the native message in both cases.
  The control with the current Kandev subscription received only the echo.
- A temporary adapter test on `efb795207097` supplied the captured startup pair
  and replayed four idle pairs. The adapter emitted five ordinary assistant
  chunks. The expected zero-echo assertion failed.
- A temporary SQLite test passed by demonstrating the defect. Going through
  canonical projection, one captured echo on an idle session wrote one message
  in a newly created turn. The startup wire probe used synthetic skills.
  The idle cadence came from the issue report and was replayed in Kandev.

The live ACP subscription in `adapter_helpers.go` requests compaction and usage
events. `decodeCopilotNativeEvent` also omits `session.warning` from its event
types. The echo then reaches `convertMessageChunkWithProtocolID` as assistant
text. With no open turn, `canonicalDeliveryTurnWithCreationTx` creates one.

The 100-character capture supplies this native `data` for the regression.

```json
{
  "warningType": "skill_budget",
  "message": "4 of 4 skills exceeded the 100-character skill prompt budget and were partially or completely redacted. Set SKILL_CHAR_BUDGET to adjust (too many skills can degrade model performance)."
}
```

In the fixture, use the same test session ID for both frames. Set the chunk's
text to `Warning: ` plus the message from that data.

## Scope

### In scope

- Qualified Copilot ACP warnings at startup, during a prompt, or while idle.
- One persisted status per Kandev session, including updates and hydration.
- Inline warning details in the existing desktop and phone chat transcript.

### Out of scope

- Repair of previously saved assistant messages and turns.
- General ACP notice adoption or changes to the Copilot CLI version pin.
- Other provider warning conditions.

## Technical approach

1. Add the warning opt-in to compatible Copilot launches. Extend the existing
   native notification decoder and ordered worker to consume just the paired echo.
   The binding barrier publishes validated startup warnings for the returned ID.
2. Carry the normalized warning through the session delivery path. Commit its
   first receipt time, latest message, and revision with the delivery cursor.
   Publish the committed snapshot through the session-detail subscription.
3. Use the existing inline status layout and transcript placement helper.
   Merge snapshots by revision and use the first receipt time for placement.
   The stable row ID stays outside unread calculations.

The message table requires a turn foreign key. The session warning fields use
the storage boundary from the managed plugin warning. A stored revision lets
live delivery and hydration agree on the latest details after reconnect.
The separate opt-in lets an older backend launch a newer helper safely.
[Managed plugin warning precedent](../../specs/agents/system-design/acp-session-events.md#copilot-managed-plugin-refresh-warnings)
[Delivery durability decision](../../decisions/2026-10-29-coalesced-delivery-durability-barrier.md)

| Runtime and event | Result | Evidence |
| --- | --- | --- |
| Copilot ACP 1.0.123, qualified root warning and adjacent echo | One session status, with the echo consumed | Two isolated wire captures and planned adapter regression |
| Copilot ACP 1.0.124, qualified pair | Same path for warnings the CLI reports | Startup capture in issue #5799 |
| Copilot ACP, native warning only | Session status from the typed warning | Adapter regression |
| Copilot ACP, absent opt-in or unpaired chunk | Regular handling for the standalone chunk | 1.0.123 control probe and planned adapter regression |
| Other ACP providers and transport paths | Their existing dispatch handles these frames | Capability and adapter regressions |

## ASCII UI preview

**UI-01. Copilot transcript after a startup warning and an idle refresh**

Current behavior from issue #5799, with intervening conversation omitted.

```text
Copilot   Warning: Skill prompt budget exceeded.
          ... prompt and reply ...
Copilot   Warning: Skill prompt budget exceeded.
Copilot   Warning: Skill prompt budget exceeded.
          [Composer]
```

Proposed transcript after the details change.

```text
 (i)      Copilot skill prompt budget warning
          3 of 4 skills exceeded the 450-character budget.
          ... prompt and reply ...
          [Composer]
```

The status stays at its first occurrence. The example shortens the provider
details for the preview. Desktop and phone use one vertical transcript scroller.
On a phone, the details wrap in the status row above the regular composer.
The row is informational and has no controls. Use the managed plugin warning's
inline layout and check text contrast and containment.
This view covers `009.1`, `009.2`, `009.3`, and `009.5`.

## Tests

| Acceptance | Check |
| --- | --- |
| `009.1`, `009.3` | `TestCopilotSkillBudgetWarningBypassesAssistantOutput` replays the startup pair and four idle pairs. |
| `009.4`, `009.5` | `TestCopilotSkillBudgetWarningPairBoundaries` checks ownership, ordering, load replay, and fallback text. |
| `009.2`, `009.3`, `009.5` | `TestCopilotSkillBudgetWarningProjection` covers first write, changes, retries, rollback, and pruning. Lifecycle checks assert empty turn and submission IDs. |
| `009.2`, `009.5` | The session-view test delivers revision 2 before a stale snapshot and checks the stable warning row. |

## E2E tests

| Project and spec | Flow | Acceptance |
| --- | --- | --- |
| `chromium`, `tests/chat/copilot-skill-budget-warning.spec.ts` | Startup warning, idle repeats, changed details, reload, and a normal next reply | `009.1` through `009.5` |
| `mobile-chrome`, `tests/chat/mobile-copilot-skill-budget-warning.spec.ts` | Same session status across a change and reload. Check wrapping, contrast, and the composer. | `009.1`, `009.2`, `009.3`, `009.5` |

## Work orders

- [x] [Task 01. Show one Copilot skill prompt budget warning](task-01-show-skill-budget-warning.md)

## Verification results

The focused ACP adapter, lifecycle, SQLite projection, orchestrator, DTO, and
mock-agent tests pass. The full SQLite, DTO, lifecycle, ACP adapter, process,
gateway, and orchestrator packages pass. The SQL guard, storeconformance suite
with the previous-stable upgrade fixture, changed-package Go lint, web unit
tests, typecheck, localization check and parity, Oxlint, specification catalog
and linter, and public-doc validation pass. Playwright passed on desktop and
phone, including the startup pair, two idle reports with changed details, zero
warning-only turns or unread markers, reload persistence, readable wrapping and
contrast, and a normal later reply. The ordering check uses the setup reply as
the transcript anchor before and after the warning changes and after reload.

## Risks

- Copilot emits startup warnings before session binding. The worker must
  correlate the pair before releasing the buffered warning for the bound ID.
- A retained helper uses its existing subscription. A new compatible launch
  enables the warning opt-in. One qualified warning is sufficient to create
  the status row.
- Copilot 1.0.124 reduces repeated upstream warnings. Keep a deterministic
  replay for 1.0.123 because the isolated live probe covered startup.
  [Copilot CLI 1.0.124 release notes](https://github.com/github/copilot-cli/releases/tag/v1.0.124)
