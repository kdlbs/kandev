---
id: "01-connector-details"
specification_version: 1
title: "Disclose connector details in task chat"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-ACP-SESSION-EVENTS-003
acceptance_criteria:
  - AC-AGENTS-ACP-SESSION-EVENTS-003.5
  - AC-AGENTS-ACP-SESSION-EVENTS-003.8
  - AC-AGENTS-ACP-SESSION-EVENTS-003.13
  - AC-AGENTS-ACP-SESSION-EVENTS-003.14
  - AC-AGENTS-ACP-SESSION-EVENTS-003.15
system_design:
  - ../../specs/agents/system-design/acp-session-events.md
---

# Task 01: Disclose connector details in task chat

## Summary

Show the known Copilot connector warning as a muted disclosure in every
affected task. Preserve the current status lifecycle and other warnings.

## Inputs

Use [provider notices](../../specs/agents/requirements/acp-session-events.md#req-agents-acp-session-events-003-provider-notices)
and [session rendering](../../specs/agents/system-design/acp-session-events.md#render-the-session-view).
The existing Copilot startup fixture sends the connector and skill-budget pairs.

## In scope

1. Write the predicate controls and extend the existing browser journeys
   before changing rendering. Separate raw API assertions from UI selectors,
   including the helper's DOM order check.
2. Reuse `COPILOT` in the notice utility. Accept optional `agent_type` for
   presentation so the legacy plugin call still works. Branch only on the
   exact documented fields. Use a row-local disclosure with a native button,
   `aria-expanded` and the existing localized show/hide labels. Follow
   `ExpandableRow` focus and touch sizing but keep the triangle visible on
   phones rather than replacing it with a chevron.
3. Translate the summary and explanation in all task catalogs. Generate
   Traditional Chinese and pseudo locales using the web scripts.

## Out of scope

Protocol, storage, cross-task preferences, notification and retry changes.

## Acceptance

1. Only the exact warning uses the muted triangle and localized summary.
2. Keyboard, click and tap reveal and collapse the approved explanation,
   with no invented connector list, clipping or new scroll container.
3. Each affected task starts collapsed. Reload keeps the notice in place
   without a duplicate, assistant echo or new turn.

## ASCII UI preview

[UI-01](plan.md#ascii-ui-preview), desktop and phone, 003.5, 003.8, 003.13-15:

```text
[!] Some Copilot connectors are unavailable    Show details
[!] Some Copilot connectors are unavailable    Hide details
    | Managed connectors failed to load.
    | Local and self-hosted MCP still work. Names unknown.
```

Alternative states, abbreviated copy. Follow the plan for full text.
Wrap in the chat scroller on phone with a 44px minimum header target.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/lib/session-notices.ts",
    "apps/web/lib/session-notices.test.ts",
    "apps/web/components/task/chat/messages/session-notice-message.tsx",
    "apps/web/components/task/chat/messages/status-message.tsx",
    "apps/web/components/task/chat/use-session-notice-status-messages.ts",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-tw/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/backend/cmd/mock-agent/copilot_skill_budget_fixture.go",
    "apps/web/e2e/tests/chat/copilot-skill-budget-warning-helpers.ts",
    "apps/web/e2e/tests/chat/copilot-skill-budget-warning.spec.ts",
    "apps/web/e2e/tests/chat/mobile-copilot-skill-budget-warning.spec.ts"
  ],
  "scenarios": [
    {
      "id": "fallback",
      "owner": "01-connector-details",
      "ac": ["AC-AGENTS-ACP-SESSION-EVENTS-003.14"],
      "setup": "Use the persisted warning shape with empty and omitted optional fields.",
      "action": "Change provider, title, severity, condition or description independently.",
      "expected": "Only the original warning qualifies. New connector details cannot be hidden.",
      "check": "Vitest isCopilotConnectorWarning cases in lib/session-notices.test.ts",
      "surfaces": []
    },
    {
      "id": "disclosure",
      "owner": "01-connector-details",
      "cadence": "focused",
      "ac": ["AC-AGENTS-ACP-SESSION-EVENTS-003.5","AC-AGENTS-ACP-SESSION-EVENTS-003.8","AC-AGENTS-ACP-SESSION-EVENTS-003.13","AC-AGENTS-ACP-SESSION-EVENTS-003.14","AC-AGENTS-ACP-SESSION-EVENTS-003.15"],
      "setup": "Start the Copilot warning fixture in each browser project.",
      "action": "Click and use keyboard on desktop, tap on phone, expand and collapse, reload while open and visit a second affected desktop task.",
      "expected": "One muted warning before the skill notice and reply, collapsed on fresh load and in the second task. Inline details explain managed failure, retained servers and unknown names. No echo, overflow or extra turn.",
      "check": "Run both listed Playwright specs, inspect UI-01 and retain collapsed and expanded captures per viewport.",
      "surfaces": ["desktop","phone"]
    }
  ]
}
```

## Verification

From the root, capture the failing focused case first. For `fallback` keep
Vitest results. For `disclosure` compare the icon's computed color with muted
text, measure 4.5:1 text contrast, phone target height and transcript bounds,
and check focus, expanded state and ordering against UI-01. Retain browser
reports and captures for the [UI review](../../../.agents/skills/qa/references/ui-review.md).

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm test lib/session-notices.test.ts)
(cd apps/web && pnpm run i18n:check && pnpm run i18n:parity)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm exec oxlint -c oxlint.config.mjs --deny-warnings lib/session-notices{,.test}.ts components/task/chat/messages/session-notice-message.tsx e2e/tests/chat/{copilot-skill-budget-warning-helpers.ts,copilot-skill-budget-warning.spec.ts,mobile-copilot-skill-budget-warning.spec.ts})
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/chat/copilot-skill-budget-warning.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/chat/mobile-copilot-skill-budget-warning.spec.ts)
git diff --check
```

## Files likely touched

The utility, test, notice renderer, task catalogs and three browser files in
Scenarios. The fixture and status projection are read-only inputs.

## Dependencies

None.

## Risks

Matching a substring could replace a more informative notice. The fallback
controls include a supplied description and a different provider.

## Parallelism

Sequential.

## Results

The desktop startup fixture initially found zero disclosure rows. After the
change both browser projects passed with the existing raw notice and
chronology checks. Vitest, changed-file Oxlint, i18n, typecheck and diff
checks passed. The browser commands ran together with profile coverage on
each project using checked build reuse and PR captures.

```json
[
  {
    "id":"fallback","attempt":1,"revision":"472190ae320a33c4dcbeba884ae8aedf833df4d3",
    "digest":"aeff0c9270ec4790667ffb3695d8e2e0bc5d7f04cd362786546232fbfe191075",
    "observed":"Vitest passed both empty shapes and the provider, condition, severity, extra detail and changed wording controls on working-tree inputs.",
    "evidence":["~/.cache/kdev-control/runs/4fb9af35-profile-chat/unit.log"],
    "sha256":{"~/.cache/kdev-control/runs/4fb9af35-profile-chat/unit.log":"daa1c2c58d47f64c6729b549b3ef0632ecfe06e56493fa7cbab841b4f70a295a"},
    "verdict":"pass"
  },
  {
    "id":"disclosure","attempt":1,"revision":"472190ae320a33c4dcbeba884ae8aedf833df4d3",
    "digest":"aeff0c9270ec4790667ffb3695d8e2e0bc5d7f04cd362786546232fbfe191075",
    "observed":"Both Copilot startup specs passed. Enter, click and tap toggled details. Reload and a second task started collapsed. Order, no echo, no extra turn, mobile contrast and containment checks passed.",
    "evidence":["~/.cache/kdev-control/runs/4fb9af35-profile-chat/desktop/e2e.log","~/.cache/kdev-control/runs/4fb9af35-profile-chat/phone/e2e.log"],
    "sha256":{
      "~/.cache/kdev-control/runs/4fb9af35-profile-chat/desktop/e2e.log":"50b17a9d2a2c3973fcaf6fecfdab1079db3f699fc3bd88c0c68fe3dfc9492b4e",
      "~/.cache/kdev-control/runs/4fb9af35-profile-chat/phone/e2e.log":"c3fac9882374a2b304bdcc67b0c045ba9c83d11e86c582a985732bc0c985ca2e",
      "~/.cache/kdev-control/runs/4fb9af35-profile-chat/desktop/copilot-skill-budget-warning--connector-expanded.png":"2bb83498882e2d282c5e2cfcb78c2e7421246c223c865d9a3404657051cbb0ff",
      "~/.cache/kdev-control/runs/4fb9af35-profile-chat/phone/mobile-copilot-skill-budget-warning--connector-expanded.png":"5b68c42f5ca1cd69ea2e4205b16b435092a01e49c22ef34d74f284d52ec13df3"
    },
    "verdict":"pass",
    "review":{
      "desktop":{"capture":"~/.cache/kdev-control/runs/4fb9af35-profile-chat/desktop/copilot-skill-budget-warning--connector-expanded.png","simplicity_verdict":"pass","simplicity":"The whole row reveals the explanation in place.","visual_verdict":"pass","visual":"Muted triangle and text align with startup rows and keyboard focus is visible."},
      "phone":{"capture":"~/.cache/kdev-control/runs/4fb9af35-profile-chat/phone/mobile-copilot-skill-budget-warning--connector-expanded.png","simplicity_verdict":"pass","simplicity":"Visible show and hide actions need no hover or additional navigation.","visual_verdict":"pass","visual":"Details wrap inside the transcript and the full header provides a 44px or taller touch target."}
    }
  },
  {
    "id":"fallback","attempt":2,"revision":"0b300d90cd29bc7b35213a4fa4e71a439d1de61a",
    "resolution":"Repeated the notice predicate suite after merging upstream translations.",
    "digest":"4cee518b0f8d602c0b9a7803eb9304fcb23f8b31e1ce2a3ff0abc4954e96542a",
    "observed":"The exact Copilot fallback cases passed in the focused unit batch.",
    "evidence":["~/.cache/kdev-control/runs/4fb9af35-pr-candidate/unit.log"],
    "sha256":{"~/.cache/kdev-control/runs/4fb9af35-pr-candidate/unit.log":"ed8e00555bbbec86517a2500217095a94574f62053bac57cbbada0e52c3579b6"},
    "verdict":"pass"
  },
  {
    "id":"disclosure","attempt":2,"revision":"0b300d90cd29bc7b35213a4fa4e71a439d1de61a",
    "resolution":"Repeated startup notice journeys with upstream activity rendering.",
    "digest":"4cee518b0f8d602c0b9a7803eb9304fcb23f8b31e1ce2a3ff0abc4954e96542a",
    "observed":"Both browser batches passed, including collapsed startup and expanded details.",
    "evidence":["~/.cache/kdev-control/runs/4fb9af35-pr-candidate/desktop/e2e.log","~/.cache/kdev-control/runs/4fb9af35-pr-candidate/phone/e2e.log"],
    "sha256":{
      "~/.cache/kdev-control/runs/4fb9af35-pr-candidate/desktop/e2e.log":"52b49824e1d2e47b9fa2a0f9705c0bc10903c43330b21d603815c7428cbbfad1",
      "~/.cache/kdev-control/runs/4fb9af35-pr-candidate/phone/e2e.log":"c7febb40831399b62af06676ddb624764f765718ccf2f9308c8ebb57e2b5e07a",
      "~/.cache/kdev-control/runs/4fb9af35-pr-candidate/desktop/copilot-skill-budget-warning--connector-expanded.png":"a9052389f4dd0d7c45ee927f620af826aefc2d060ee0f95da76742d1c91efa9e",
      "~/.cache/kdev-control/runs/4fb9af35-pr-candidate/phone/mobile-copilot-skill-budget-warning--connector-expanded.png":"249b4b5d9c9cf2ca6376adcab222fce9ec2e3a3bf2abc4993194c002dbd6f2ff"
    },
    "verdict":"pass",
    "review":{
      "desktop":{"capture":"~/.cache/kdev-control/runs/4fb9af35-pr-candidate/desktop/copilot-skill-budget-warning--connector-expanded.png","simplicity_verdict":"pass","simplicity":"The explanation stays attached to one row.","visual_verdict":"pass","visual":"The expanded description stays within the transcript."},
      "phone":{"capture":"~/.cache/kdev-control/runs/4fb9af35-pr-candidate/phone/mobile-copilot-skill-budget-warning--connector-expanded.png","simplicity_verdict":"pass","simplicity":"The full disclosure remains tappable.","visual_verdict":"pass","visual":"The explanation wraps within the phone width."}
    }
  }
]
```
