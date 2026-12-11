---
id: "02-ingest-native-provider-notices"
title: "Receive structured notices from ACP and Codex"
status: done
wave: 2
depends_on:
  - "01-project-copilot-session-notices"
plan: "plan.md"
requirements:
  - REQ-AGENTS-ACP-SESSION-EVENTS-003
  - REQ-AGENTS-ACP-SESSION-EVENTS-004
acceptance_criteria:
  - AC-AGENTS-ACP-SESSION-EVENTS-003.1
  - AC-AGENTS-ACP-SESSION-EVENTS-003.2
  - AC-AGENTS-ACP-SESSION-EVENTS-003.3
  - AC-AGENTS-ACP-SESSION-EVENTS-003.4
  - AC-AGENTS-ACP-SESSION-EVENTS-003.5
  - AC-AGENTS-ACP-SESSION-EVENTS-003.6
  - AC-AGENTS-ACP-SESSION-EVENTS-003.7
  - AC-AGENTS-ACP-SESSION-EVENTS-003.8
  - AC-AGENTS-ACP-SESSION-EVENTS-004.1
  - AC-AGENTS-ACP-SESSION-EVENTS-004.2
  - AC-AGENTS-ACP-SESSION-EVENTS-004.3
system_design:
  - ../../specs/agents/system-design/acp-session-events.md
---

# Receive structured notices from ACP and Codex

## Summary

Feed standard ACP notices and session-scoped Codex app-server warnings into
the shared session notice path. Verify the supported Claude and Codex wire
shapes and the desktop and phone transcript.

## In scope

- Advertise `session.notices` when an interactive ACP launch can durably
  deliver notices. Decode the SDK notice variant and validate ownership,
  severity, and text.
- Map native Codex `warning` with an eligible root thread. Use the same
  occurrence rules for Codex ACP and Claude's standard notice.
- Extend the ACP fixture and add desktop and phone scenarios for occurrence
  identity, recovery, and rendering. Document provider session notices in
  `docs/public/sessions-and-review.md` after verification.

## Out of scope

- New matches on assistant text, process-level config warnings, and advisory
  data from unbound or child sessions.
- Native Claude AIR failure or retry handling and changes to existing
  provider version pins.

## Acceptance

1. Fixtures from the actual ACP notice and native Codex wire shapes reach the
   shared projector as session notices. Match the root identity before
   publication and honor the capability gate for utilities and older helpers.
2. Replaying a receipt preserves one row. Independent equal-text advisories
   show separate rows. Warning and error severity use presentation-only state.
3. Desktop and phone show plain-text details at the expected transcript
   positions after reload. The ordinary reply, turn state, and unread state
   follow the existing conversation events.

## ASCII UI preview

UI-01 is the provider notice portion of the
[transcript preview](plan.md#ascii-ui-preview).

```text
! Model fallback
  Claude continued with another model.
  Agent reply
```

Use the shared notice renderer. Keep details in the existing transcript
scroller and wrap them on phones.

## Verification

```bash
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 \
  -run 'SessionNotice|ClientCapabilities|CopilotSkillBudget' \
  ./internal/agentctl/server/adapter/transport/acp \
  ./internal/agentctl/server/adapter/transport/codexappserver \
  ./internal/agentctl/server/process ./internal/agent/runtime/lifecycle ./cmd/mock-agent)
node scripts/validate-public-docs.mjs
```

Run the [managed browser check](plan.md#browser-verification) with the ACP mock
on both viewports. The native Codex tests send a typed event through the
notification handler. The ACP fixture tests browser behavior through the shared
projector.

## Files likely touched

- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_helpers.go`,
  `adapter_updates.go`, adjacent SDK notice and startup tests.
- `apps/backend/internal/agentctl/server/adapter/transport/codexappserver/adapter.go`
  and its protocol tests.
- `apps/backend/cmd/mock-agent/`, `apps/web/e2e/tests/chat/session-notice.spec.ts`,
  `apps/web/e2e/tests/chat/mobile-session-notice.spec.ts`, and
  `docs/public/sessions-and-review.md`.

## Dependencies and risks

Task 01 provides the capability and committed notice path. The provider can
choose different fallback output after advertisement, so verify recognized
capability and full delivery together. Reject a warning tied to a stale thread
or replay phase before attributing it to the current session.

## Results

- The new ACP wire case first lost the pre-binding notice. The Codex case
  first received zero warnings for its thread. Both passed after intake was wired.
- The Go race command in Verification passed. The ACP, Codex app-server, and
  mock-agent tests passed again after the final ACP edit.
- The two standard notice cases in the
  [managed browser check](plan.md#browser-verification) passed on desktop and phone.
  They cover two equal-text occurrences, an advisory with error severity, plain
  text details, one turn, and stable order in the boot payload and transcript
  after reload.
- `node --test scripts/validate-public-docs.test.mjs` passed 63 tests.
  `node scripts/validate-public-docs.mjs` validated 59 documents.
  `python3 scripts/list-docs.py validate`,
  `python3 scripts/lint-spec-files.py --all`, and `git diff --check` passed.
