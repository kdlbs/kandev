---
id: "03-home"
specification_version: 1
title: "Quick Chat on empty Home"
status: done
wave: 3
depends_on: ["02-kanban"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-WORKSPACE-APPS-004
acceptance_criteria:
  - AC-UI-WORKSPACE-APPS-004.1
  - AC-UI-WORKSPACE-APPS-004.2
system_design:
  - ../../specs/ui/system-design/workspace-apps.md
---

# Task 03 · Quick Chat on empty Home

## Summary

The empty workspace starts Quick Chat or guides the user to agent setup. It retains the existing session lifecycle.

## In scope

- Fill the existing core Home body using QuickChatSetup and the single useQuickChatModal owner. Share draft and acceptance handling. Show up to three recent workspace chats and retain access to older sessions. Respect the saved profile and workspace default. Preselect a sole available profile or open the picker on Send. Route permitted users without a profile to agent setup.
- Keep setup work behind the empty Home route. Scope drafts and pending receipts by surface, user and workspace. Lock synchronously before dispatch and reconcile ambiguous results with the existing creation ID. Preserve text and attachments on rejection. Send the opening text and attachments through the existing start request. Keep the current view when the user leaves Home or presses Escape before acceptance.
- Keep the existing mobile menu sheet for the picker. Compose inline for direct access on every visit. Let PageShell scroll when space runs out, respect safe areas and keep touch targets at least 44px. Focus automatically only on desktop.
- Check every state in both themes. Verify the layout with pseudo-localization and the longest picker label. Compare cold JavaScript bytes, HTTP requests and WebSocket actions against the parent with Kanban on and off. Require no extra startup requests with Kanban on. Leave sidebar and future app tiles out of scope.

## Out of scope

New chat transport, task creation rules and onboarding redesign.

## Acceptance

- Keep the composer usable with the phone keyboard open. Keep the editor still when sending or showing a rejection. Retries after lost acknowledgement must leave exactly one session and opening message.
- Preserve the recovery path and confirm it after reload on both form factors.

## ASCII UI preview

[Combined views](plan.md#ascii-ui-preview)

### UI-04 · Quick Chat on empty Home

AC-UI-WORKSPACE-APPS-004.1, AC-UI-WORKSPACE-APPS-004.2

```text
Desktop sidebar + picker | Phone menu -> picker
Home -> centred Quick Chat + recent chats -> session | No profile -> Connect an agent
```

Required layout states for desktop and phone include loading, empty workspace, no agent, restricted setup, centred composer, keyboard open, sending, retry and accepted session.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "docs/public/use-kandev.md",
    "apps/web/components/quick-chat/quick-chat-agent-picker.tsx",
    "apps/web/components/quick-chat/quick-chat-home-setup.tsx",
    "apps/web/components/quick-chat/quick-chat-home-target.ts",
    "apps/web/components/quick-chat/quick-chat-modal.tsx",
    "apps/web/components/quick-chat/quick-chat-provider.tsx",
    "apps/web/components/quick-chat/quick-chat-setup-fields.tsx",
    "apps/web/components/quick-chat/quick-chat-setup-layout.tsx",
    "apps/web/components/quick-chat/quick-chat-setup-profile-validation.test.tsx",
    "apps/web/components/quick-chat/quick-chat-setup-test-support.tsx",
    "apps/web/components/quick-chat/quick-chat-setup.tsx",
    "apps/web/components/quick-chat/use-agent-selection-retention.test.ts",
    "apps/web/components/quick-chat/use-quick-chat-agent-selection.ts",
    "apps/web/components/quick-chat/use-quick-chat-creation.test.tsx",
    "apps/web/components/quick-chat/use-quick-chat-creation.ts",
    "apps/web/components/quick-chat/use-quick-chat-modal.ts",
    "apps/web/components/quick-chat/use-quick-chat-setup-draft-generation.test.ts",
    "apps/web/components/quick-chat/use-quick-chat-setup-draft.ts",
    "apps/web/components/workspace-home-recent-chats.tsx",
    "apps/web/components/workspace-home.test.tsx",
    "apps/web/components/workspace-home.tsx",
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/e2e/tests/auth/workspace-apps-kanban-access.spec.ts",
    "apps/web/e2e/tests/settings/mobile-workspace-apps-home.spec.ts",
    "apps/web/e2e/tests/settings/workspace-apps-home-journeys.ts",
    "apps/web/e2e/tests/settings/workspace-apps-home.spec.ts",
    "apps/web/e2e/tests/settings/workspace-apps-kanban-helpers.ts",
    "apps/web/e2e/tests/settings/workspace-apps-kanban-journeys.ts",
    "apps/web/e2e/tests/settings/workspace-apps-kanban-visual.ts",
    "apps/web/hooks/domains/settings/agent-list-resource.test.ts",
    "apps/web/hooks/domains/settings/agent-list-resource.ts",
    "apps/web/hooks/domains/settings/use-settings-data.ts",
    "apps/web/lib/navigation/workspace-apps.ts",
    "apps/web/src/kanban-route-startup.test.tsx",
    "apps/web/src/kanban-route.tsx",
    "apps/web/src/locales/en/settings.json",
    "apps/web/src/locales/fr/settings.json",
    "apps/web/src/locales/ja/settings.json",
    "apps/web/src/locales/ko/settings.json",
    "apps/web/src/locales/pseudo/settings.json",
    "apps/web/src/locales/pt-pt/settings.json",
    "apps/web/src/locales/zh-cn/settings.json",
    "apps/web/src/locales/zh-hk/settings.json",
    "apps/web/src/locales/zh-tw/settings.json"
  ],
  "scenarios": [
    {
      "id": "send",
      "ac": [
        "AC-UI-WORKSPACE-APPS-004.1"
      ],
      "owner": "03-home",
      "setup": "all off, two workspaces and selectable profile",
      "action": "switch drafts, send, leave and return during the request or response, lose acknowledgement, reconnect and retry",
      "expected": "Home stays visible on return, the scoped draft clears on acceptance, exactly one session and opening message",
      "check": "Run send in both Playwright files below and review rendered states, focus and keyboard access. Compare with components/quick-chat/use-quick-chat-creation.test.tsx case send. Seed four chats and verify three recent entries, correct reopen identity, access to the fourth via history and no cross-workspace leakage.",
      "surfaces": [
        "desktop/composer",
        "desktop/keyboard",
        "desktop/pending",
        "desktop/retry",
        "desktop/session",
        "phone/composer",
        "phone/keyboard",
        "phone/pending",
        "phone/retry",
        "phone/session",
        "desktop/recent",
        "phone/recent"
      ]
    },
    {
      "id": "connect",
      "ac": [
        "AC-UI-WORKSPACE-APPS-004.2"
      ],
      "owner": "03-home",
      "setup": "no workspace then workspace with no profile",
      "action": "load, fail and retry profile fetch, check restricted viewer, configure agent and return",
      "expected": "no premature send or setup, permitted setup returns to usable chat",
      "check": "Run connect in both Playwright files below and review rendered states, focus and keyboard access. Compare with hooks/domains/settings/agent-list-resource.test.ts case connect.",
      "surfaces": [
        "desktop/no-workspace",
        "desktop/loading",
        "desktop/error",
        "desktop/restricted",
        "desktop/connect",
        "desktop/ready",
        "phone/no-workspace",
        "phone/loading",
        "phone/error",
        "phone/restricted",
        "phone/connect",
        "phone/ready"
      ]
    }
  ]
}
```

## Verification

A retry can duplicate an accepted message. Drop the acknowledgement and count sessions and first messages after reconnect. Use the real Quick Chat fixture with a test agent. Compare persisted session IDs and first messages before and after retry.
Run the scenario cases above on both projects. Record independent readback,
screens and keyboard review per state. Install dependencies once per fresh
worktree. Apply the package checks in [the plan](plan.md#tests).

```bash
set -e
pnpm --dir apps install --frozen-lockfile
pnpm --dir apps/web exec vitest run components/workspace-home.test.tsx components/quick-chat/use-agent-selection-retention.test.ts components/quick-chat/use-quick-chat-creation.test.tsx hooks/domains/settings/agent-list-resource.test.ts components/quick-chat/use-quick-chat-setup-draft-generation.test.ts components/quick-chat/quick-chat-setup-profile-validation.test.tsx
flock /tmp/epic-6215-heavy.lock pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/settings/workspace-apps-home.spec.ts
flock /tmp/epic-6215-heavy.lock pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/settings/mobile-workspace-apps-home.spec.ts
flock /tmp/epic-6215-heavy.lock pnpm --dir apps/web e2e:run --host --shards 1 --project auth tests/auth/workspace-apps-kanban-access.spec.ts
git diff --check
```

## Files likely touched

- `apps/web/components/workspace-home.tsx`
- `apps/web/components/quick-chat/quick-chat-modal.tsx`
- `apps/web/components/quick-chat/quick-chat-setup.tsx`
- `apps/web/components/quick-chat/use-quick-chat-modal.ts`
- `apps/web/components/quick-chat/use-quick-chat-creation.ts`
- `apps/web/components/quick-chat/use-quick-chat-creation.test.tsx`
- `apps/web/lib/navigation/workspace-apps.ts`
- `apps/web/e2e/tests/settings/workspace-apps-home.spec.ts`
- `apps/web/e2e/tests/settings/mobile-workspace-apps-home.spec.ts`
- `apps/web/e2e/fixtures/test-base.ts`
- All supported settings locale files listed in Scenarios.

## Dependencies

02-kanban.

## Risks

A retry can duplicate an accepted message. Drop the acknowledgement and count sessions and first messages after reconnect.

## Parallelism

sequential

## Inputs

[Design](../../specs/ui/system-design/workspace-apps.md), REQ-UI-WORKSPACE-APPS-004, the source inventory above and the existing startup-page Playwright patterns.

## Results

The first retry test caught an extra lookup in the Quick Chat launcher.
Home now checks uncertain submissions before retrying and the launcher
keeps its existing behavior. The two profile tests first failed with an
empty selection. They passed after Home began selecting a sole profile
and opening the existing picker on Send when a choice remains.

The first managed runs exposed an early picker interaction after switching
workspaces and a desktop dismissal check that targeted a phone control.
The journeys now wait for the option list to close and use Escape on
desktop. The integrated run used isolated build inputs after a concurrent
merge invalidated the earlier build. A temporary capture fixture now
supplies two profiles in the catalog response so a refresh keeps both.
The desktop settings conflict capture timed out on a previous run.
The combined checks below include the replay with the updated sidebar.

Compared cold Chromium loads of the same workspace fixture at 9068b039daf0
and 62c37f62f560. The sample includes HTTP and WebSocket traffic through
three seconds after the landing view appeared. It excludes local blob
reads. Summing the 127 JavaScript responses in each build gave 19,841,868
and 19,853,100 bytes respectively, or 5,552,738 and 5,555,922 bytes after
gzip compression. The increase was 11,232 bytes raw and 3,184 bytes gzipped.
An experimental lazy import added six script requests with Kanban enabled.
Keeping the existing chunk boundaries avoided those requests.

With Kanban enabled both builds issued the same 181 HTTP requests and
four WebSocket actions after normalizing asset hashes and generated IDs.
With Kanban disabled HTTP requests rose from 175 to 179 for the selected
agent logo, repository discovery, repository sets and remote credentials.
Both builds sent four WebSocket actions. Recent chats used local state.

Reviewed the 1440, 1024 and 390 pixel layouts in both themes, including a
long title, a short window and the French profile prompt. The phone test
simulates a reduced visual viewport. The composer ended 12 pixels above
the simulated keyboard and did not autofocus on navigation.

The profile badge text initially sat two CSS pixels above its neighbours.
After centring the badge contents in the Home phone picker, the name,
profile text, badge and arrow all measured 605.671875 CSS pixels from
the top at 390 by 844 in both themes. Both alignment checks passed.

Review found that leaving Home before the start response could leave the
created session empty. The accepted session now receives the opening
message through the start request. Server dispatch continues after a
workspace switch, navigation or tab closure. Only an active, undismissed
Home opens the accepted chat. Status recovery skips local delivery.
The upload test also caught a race on desktop.
The new form now receives files that finish uploading after it reopens.

First-open checks used separate fresh databases and clean browser contexts.
Main and the Home branch both returned one Default Workspace before the
first navigation. The screenshots matched byte for byte at 1440 pixels in
light mode and 390 pixels in dark mode. Desktop showed AI Agents with
four onboarding steps. The phone showed Backlog and Add task. The viewer
who lost their last membership saw the workspace creation action.

The integrated suite passed 440 focused web tests in 38 files and two
backend tests for the opening prompt. Chromium passed 29 cases, including
the two startup probes. Mobile Chrome passed 14 cases in the combined
run. Capturing Home immediately after task recovery timed out on the
phone and in a desktop replay. Both projects passed twice after checking
the editor on each return and capturing Home after archival. The authenticated viewer journey passed at both viewport
sizes. The coordinator approved the desktop and phone layouts.

A second review reproduced two cases when returning to Home before
the original request finished. The returned form now waits for the
live request. Both timings passed with one POST, one user message,
no dialog and an empty editable composer. Reload still recovers from
the stored receipt.

```json
[
  {
    "id": "send",
    "attempt": 1,
    "revision": "62c37f62f560d3b282edeb340c019a7d8bd04de4",
    "digest": "07b2fe080cce92ed1063c1203ae0dbd8f259507652e2b11f4dc12385be77ac23",
    "verdict": "pass",
    "observed": "Home stayed visible and editable after leaving and returning with the request or the reply held. Both cases produced one POST and one message. Desktop and phone also recovered a lost acknowledgement with one session and one message.",
    "evidence": [
      "/root/.cache/kdev-control/runs/blank-home/direct/remount-unit.log",
      "/root/.cache/kdev-control/runs/blank-home/direct/remount-types.log",
      "/root/.cache/kdev-control/runs/blank-home/direct/remount-chromium.log",
      "/root/.cache/kdev-control/runs/blank-home/direct/remount-mobile.log",
      "/root/.cache/kdev-control/runs/blank-home/direct/remount-red.log",
      "/root/.cache/kdev-control/runs/blank-home/review/probe9.log",
      "/root/.cache/kdev-control/runs/blank-home/direct/updated-false.json",
      "/root/.cache/kdev-control/runs/blank-home/direct/updated-true.json",
      "/root/.cache/kdev-control/runs/blank-home/direct/parent-false.json",
      "/root/.cache/kdev-control/runs/blank-home/direct/parent-true.json",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/1440-light-ready.png",
      "/root/.cache/kdev-control/runs/blank-home/direct/remount-chromium/settings-workspace-apps-ho-1b1f5-h-the-same-chat-and-message-chromium/home-keyboard.png",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/1440-light-sending.png",
      "/root/.cache/kdev-control/runs/blank-home/direct/remount-chromium/settings-workspace-apps-ho-1b1f5-h-the-same-chat-and-message-chromium/home-retry.png",
      "/root/.cache/kdev-control/runs/blank-home/direct/remount-chromium/settings-workspace-apps-ho-1b1f5-h-the-same-chat-and-message-chromium/home-session.png",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/390-light-ready.png",
      "/root/.cache/kdev-control/runs/blank-home/direct/remount-mobile/settings-mobile-workspace--89b99-h-the-same-chat-and-message-mobile-chrome/home-keyboard.png",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/390-light-sending.png",
      "/root/.cache/kdev-control/runs/blank-home/direct/remount-mobile/settings-mobile-workspace--89b99-h-the-same-chat-and-message-mobile-chrome/home-retry.png",
      "/root/.cache/kdev-control/runs/blank-home/direct/remount-mobile/settings-mobile-workspace--89b99-h-the-same-chat-and-message-mobile-chrome/home-session.png",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/1440-light-recent.png",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/390-light-recent.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/blank-home/direct/remount-unit.log": "21808ae927e864213ed712d7541c4f520d59ff058ff456bbf4ea4fcfb20ae656",
      "/root/.cache/kdev-control/runs/blank-home/direct/remount-types.log": "0e4e51daca6975cc097bc94fa8e9efde47c33072ce3946676ee1dafd821e5125",
      "/root/.cache/kdev-control/runs/blank-home/direct/remount-chromium.log": "c56fd1befe2cfb5e5dd72a584c78d0238ad537e96bda8c47265278c7893db064",
      "/root/.cache/kdev-control/runs/blank-home/direct/remount-mobile.log": "412aaab4eb458d2cb65acc1a81d9607c5460107f9c704d73bbe85ac8270ac667",
      "/root/.cache/kdev-control/runs/blank-home/direct/remount-red.log": "6146b7700896cde43277fa2ba070de80f2e79aa2c710128006b3bfa4900f6517",
      "/root/.cache/kdev-control/runs/blank-home/review/probe9.log": "0105d489c213a38d90eb939bc91bf883305dc8941cf92beef3fb1b918acdfb25",
      "/root/.cache/kdev-control/runs/blank-home/direct/updated-false.json": "a509000ce2375a9c3d94ee7e7320fc630d4e0e63574fe76fc058f156a6922d10",
      "/root/.cache/kdev-control/runs/blank-home/direct/updated-true.json": "6d866fa0eaf945b0fd6d1403577b432868df937ac8d9849231c18cd6cb2ee817",
      "/root/.cache/kdev-control/runs/blank-home/direct/parent-false.json": "69fc689932b3a6844da28c6e592705899fcb3581e92b343533f31df9ae1ae92e",
      "/root/.cache/kdev-control/runs/blank-home/direct/parent-true.json": "1f92d06719d323a699f46609a569aac02581bc216048ba82f09e601ab0a38fac",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/1440-light-ready.png": "e1bb04f1ed06a50900a72b749fcf79e175beaa9dc0adfcf0188852594b8e41c5",
      "/root/.cache/kdev-control/runs/blank-home/direct/remount-chromium/settings-workspace-apps-ho-1b1f5-h-the-same-chat-and-message-chromium/home-keyboard.png": "90fbc850a1459c3037053493254f77eb2217ea286fbb4a7d461f6d57e2cf7e81",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/1440-light-sending.png": "7f0f3e2c9261f9584bc7ead1f9d6c8fa5610ae5fd9e1e74c4c83b278e29ab8dd",
      "/root/.cache/kdev-control/runs/blank-home/direct/remount-chromium/settings-workspace-apps-ho-1b1f5-h-the-same-chat-and-message-chromium/home-retry.png": "cb0c69bf32d4682ca4194e01b4dd0e9687484aa1228df88a5372863d6dd514b1",
      "/root/.cache/kdev-control/runs/blank-home/direct/remount-chromium/settings-workspace-apps-ho-1b1f5-h-the-same-chat-and-message-chromium/home-session.png": "51733a41f45ec9c2146ae67ba5a6b576d6b17df2df63d391bdff52d6c54e0a1a",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/390-light-ready.png": "386a4f6ffbcb69ca30e991c7c94315107c33b86a195fa302392ec575c899abed",
      "/root/.cache/kdev-control/runs/blank-home/direct/remount-mobile/settings-mobile-workspace--89b99-h-the-same-chat-and-message-mobile-chrome/home-keyboard.png": "4ec6aa5049fb2a8ec4da58772b598d194b69f2a169602ee4077226cd510338a6",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/390-light-sending.png": "071e038d0e25fb0868aa0c959ed305729e6a810f36b3bcb514ace104044fac85",
      "/root/.cache/kdev-control/runs/blank-home/direct/remount-mobile/settings-mobile-workspace--89b99-h-the-same-chat-and-message-mobile-chrome/home-retry.png": "59bb2e981fd2488e812c120ced719a6199858ee26500d801cb5a192083255ab6",
      "/root/.cache/kdev-control/runs/blank-home/direct/remount-mobile/settings-mobile-workspace--89b99-h-the-same-chat-and-message-mobile-chrome/home-session.png": "960d949e681b3519ada06150105c351e77e1b9b9a504a8c149c894cd2725c3f1",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/1440-light-recent.png": "ad8fe81ffcac70defda39b06671ae1a31cbbed018f780ddb5c9d0e4fa1c0cef4",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/390-light-recent.png": "1b9d331888ad6b539f07b9f1e9c404a634d6872613bd753380ed278ac72705e4"
    },
    "review": {
      "desktop/composer": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/candidate-captures/1440-light-ready.png",
        "simplicity": "One input starts the chat directly.",
        "visual": "The heading aligns with the centre of the unified composer.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "desktop/keyboard": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/remount-chromium/settings-workspace-apps-ho-1b1f5-h-the-same-chat-and-message-chromium/home-keyboard.png",
        "simplicity": "The input is reachable without opening a dialog.",
        "visual": "Desktop focus is visible. The phone input clears the simulated keyboard.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "desktop/pending": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/candidate-captures/1440-light-sending.png",
        "simplicity": "The pending state blocks further submissions.",
        "visual": "Dimmed controls retain their positions inside the border.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "desktop/retry": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/remount-chromium/settings-workspace-apps-ho-1b1f5-h-the-same-chat-and-message-chromium/home-retry.png",
        "simplicity": "The retained draft can be retried in place.",
        "visual": "Recovery controls and message remain legible together.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "desktop/session": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/remount-chromium/settings-workspace-apps-ho-1b1f5-h-the-same-chat-and-message-chromium/home-session.png",
        "simplicity": "The accepted message opens directly in Quick Chat.",
        "visual": "The opening message is visible in the conversation.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "phone/composer": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/candidate-captures/390-light-ready.png",
        "simplicity": "One input starts the chat directly.",
        "visual": "The heading aligns with the centre of the unified composer.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "phone/keyboard": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/remount-mobile/settings-mobile-workspace--89b99-h-the-same-chat-and-message-mobile-chrome/home-keyboard.png",
        "simplicity": "The input is reachable without opening a dialog.",
        "visual": "Desktop focus is visible. The phone input clears the simulated keyboard.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "phone/pending": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/candidate-captures/390-light-sending.png",
        "simplicity": "The pending state blocks further submissions.",
        "visual": "Dimmed controls retain their positions inside the border.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "phone/retry": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/remount-mobile/settings-mobile-workspace--89b99-h-the-same-chat-and-message-mobile-chrome/home-retry.png",
        "simplicity": "The retained draft can be retried in place.",
        "visual": "Recovery controls and message remain legible together.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "phone/session": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/remount-mobile/settings-mobile-workspace--89b99-h-the-same-chat-and-message-mobile-chrome/home-session.png",
        "simplicity": "The accepted message opens directly in Quick Chat.",
        "visual": "The opening message is visible in the conversation.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "desktop/recent": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/candidate-captures/1440-light-recent.png",
        "simplicity": "Three rows reopen sessions without an extra menu.",
        "visual": "The long title truncates before the time column.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "phone/recent": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/candidate-captures/390-light-recent.png",
        "simplicity": "Three rows reopen sessions without an extra menu.",
        "visual": "The long title truncates before the time column.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      }
    },
    "resolution": "Rechecked loading and delivery after preserving in-flight requests across remounts."
  },
  {
    "id": "connect",
    "attempt": 1,
    "revision": "62c37f62f560d3b282edeb340c019a7d8bd04de4",
    "digest": "07b2fe080cce92ed1063c1203ae0dbd8f259507652e2b11f4dc12385be77ac23",
    "verdict": "pass",
    "observed": "Desktop and phone passed profile loading, setup, retry and return. The permission and onboarding paths are unchanged from the authenticated viewer and fresh-install checks.",
    "evidence": [
      "/root/.cache/kdev-control/runs/blank-home/direct/remount-unit.log",
      "/root/.cache/kdev-control/runs/blank-home/direct/remount-types.log",
      "/root/.cache/kdev-control/runs/blank-home/direct/remount-chromium.log",
      "/root/.cache/kdev-control/runs/blank-home/direct/remount-mobile.log",
      "/root/.cache/kdev-control/runs/blank-home/direct/auth.log",
      "/root/.cache/kdev-control/runs/blank-home/direct/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/no-workspace-desktop.png",
      "/root/.cache/kdev-control/runs/blank-home/direct/remount-chromium/settings-workspace-apps-ho-18379-e-and-refreshes-after-setup-chromium/home-loading.png",
      "/root/.cache/kdev-control/runs/blank-home/direct/remount-chromium/settings-workspace-apps-ho-18379-e-and-refreshes-after-setup-chromium/home-error.png",
      "/root/.cache/kdev-control/runs/blank-home/direct/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-restricted-desktop.png",
      "/root/.cache/kdev-control/runs/blank-home/direct/remount-chromium/settings-workspace-apps-ho-18379-e-and-refreshes-after-setup-chromium/home-connect.png",
      "/root/.cache/kdev-control/runs/blank-home/direct/remount-chromium/settings-workspace-apps-ho-18379-e-and-refreshes-after-setup-chromium/home-ready.png",
      "/root/.cache/kdev-control/runs/blank-home/direct/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/no-workspace-phone.png",
      "/root/.cache/kdev-control/runs/blank-home/direct/remount-mobile/settings-mobile-workspace--78d9b-e-and-refreshes-after-setup-mobile-chrome/home-loading.png",
      "/root/.cache/kdev-control/runs/blank-home/direct/remount-mobile/settings-mobile-workspace--78d9b-e-and-refreshes-after-setup-mobile-chrome/home-error.png",
      "/root/.cache/kdev-control/runs/blank-home/direct/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-restricted-phone.png",
      "/root/.cache/kdev-control/runs/blank-home/direct/remount-mobile/settings-mobile-workspace--78d9b-e-and-refreshes-after-setup-mobile-chrome/home-connect.png",
      "/root/.cache/kdev-control/runs/blank-home/direct/remount-mobile/settings-mobile-workspace--78d9b-e-and-refreshes-after-setup-mobile-chrome/home-ready.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/blank-home/direct/remount-unit.log": "21808ae927e864213ed712d7541c4f520d59ff058ff456bbf4ea4fcfb20ae656",
      "/root/.cache/kdev-control/runs/blank-home/direct/remount-types.log": "0e4e51daca6975cc097bc94fa8e9efde47c33072ce3946676ee1dafd821e5125",
      "/root/.cache/kdev-control/runs/blank-home/direct/remount-chromium.log": "c56fd1befe2cfb5e5dd72a584c78d0238ad537e96bda8c47265278c7893db064",
      "/root/.cache/kdev-control/runs/blank-home/direct/remount-mobile.log": "412aaab4eb458d2cb65acc1a81d9607c5460107f9c704d73bbe85ac8270ac667",
      "/root/.cache/kdev-control/runs/blank-home/direct/auth.log": "4a10d288a778e7d105e107a0e523ec8d937f0856081d08ac92fd184d83affe11",
      "/root/.cache/kdev-control/runs/blank-home/direct/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/no-workspace-desktop.png": "c1729812936a1c904c91e0293354d0e2505c2d3d26c9d60838f069e158aeb4dd",
      "/root/.cache/kdev-control/runs/blank-home/direct/remount-chromium/settings-workspace-apps-ho-18379-e-and-refreshes-after-setup-chromium/home-loading.png": "962b39fc33c4d5cb3e1702cbada3351f6f7b682216477b3b05dd3c1572d6396e",
      "/root/.cache/kdev-control/runs/blank-home/direct/remount-chromium/settings-workspace-apps-ho-18379-e-and-refreshes-after-setup-chromium/home-error.png": "eec74ab72e731354faf146bb4fbf2aefb212ca5a4096e25bd1b03c1ee4ce08f6",
      "/root/.cache/kdev-control/runs/blank-home/direct/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-restricted-desktop.png": "d6726ca8fcc8af851649001427d58490b0185bcbe106e690a21cfd4b6ff69130",
      "/root/.cache/kdev-control/runs/blank-home/direct/remount-chromium/settings-workspace-apps-ho-18379-e-and-refreshes-after-setup-chromium/home-connect.png": "1baa0901456117c0fbfb2c07d7c0bd187980c449b9587ea5338a3404f18da5e1",
      "/root/.cache/kdev-control/runs/blank-home/direct/remount-chromium/settings-workspace-apps-ho-18379-e-and-refreshes-after-setup-chromium/home-ready.png": "90fbc850a1459c3037053493254f77eb2217ea286fbb4a7d461f6d57e2cf7e81",
      "/root/.cache/kdev-control/runs/blank-home/direct/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/no-workspace-phone.png": "8e203a576a9ee2c08f74fdf44653141dfb5d6cdcab04b080c531795f8dbb038f",
      "/root/.cache/kdev-control/runs/blank-home/direct/remount-mobile/settings-mobile-workspace--78d9b-e-and-refreshes-after-setup-mobile-chrome/home-loading.png": "2cd3006afa6f2266a125533914352b4679c7fc8f7bae2982fcc964694d930bb9",
      "/root/.cache/kdev-control/runs/blank-home/direct/remount-mobile/settings-mobile-workspace--78d9b-e-and-refreshes-after-setup-mobile-chrome/home-error.png": "40ccfe8ff782adca5e4daece9173ce1260b7b6235b0a0dea5dbee1371db65352",
      "/root/.cache/kdev-control/runs/blank-home/direct/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-restricted-phone.png": "f152f07e7ede7fc831b3c0b6e2f4af5ffee0b95f99c815939c524ffbeb33b972",
      "/root/.cache/kdev-control/runs/blank-home/direct/remount-mobile/settings-mobile-workspace--78d9b-e-and-refreshes-after-setup-mobile-chrome/home-connect.png": "970511e795253e99ecabfc48589dca6b7ff9ee3fea937e33991bd44f8dcdac7d",
      "/root/.cache/kdev-control/runs/blank-home/direct/remount-mobile/settings-mobile-workspace--78d9b-e-and-refreshes-after-setup-mobile-chrome/home-ready.png": "aa9a12f2cfbc9bd51d945ff19dd6f6fd8abec204d6ce45b328289224bdaae37b"
    },
    "review": {
      "desktop/no-workspace": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/no-workspace-desktop.png",
        "simplicity": "One action opens workspace creation.",
        "visual": "The creation prompt is centred in the available area.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "desktop/loading": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/remount-chromium/settings-workspace-apps-ho-18379-e-and-refreshes-after-setup-chromium/home-loading.png",
        "simplicity": "One placeholder reserves the input area.",
        "visual": "The skeleton follows the size and position of the input.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "desktop/error": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/remount-chromium/settings-workspace-apps-ho-18379-e-and-refreshes-after-setup-chromium/home-error.png",
        "simplicity": "A single action retries the agent read.",
        "visual": "The outline action is visible below the heading.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "desktop/restricted": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-restricted-desktop.png",
        "simplicity": "A short explanation replaces the unavailable setup action.",
        "visual": "The guidance wraps within the content column.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "desktop/connect": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/remount-chromium/settings-workspace-apps-ho-18379-e-and-refreshes-after-setup-chromium/home-connect.png",
        "simplicity": "The primary action goes directly to agent setup.",
        "visual": "The muted description separates heading and action.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "desktop/ready": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/remount-chromium/settings-workspace-apps-ho-18379-e-and-refreshes-after-setup-chromium/home-ready.png",
        "simplicity": "Returning from agent setup reveals the composer.",
        "visual": "The heading and input fit within the available width.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "phone/no-workspace": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/no-workspace-phone.png",
        "simplicity": "One action opens workspace creation.",
        "visual": "The creation prompt is centred in the available area.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "phone/loading": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/remount-mobile/settings-mobile-workspace--78d9b-e-and-refreshes-after-setup-mobile-chrome/home-loading.png",
        "simplicity": "One placeholder reserves the input area.",
        "visual": "The skeleton follows the size and position of the input.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "phone/error": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/remount-mobile/settings-mobile-workspace--78d9b-e-and-refreshes-after-setup-mobile-chrome/home-error.png",
        "simplicity": "A single action retries the agent read.",
        "visual": "The outline action is visible below the heading.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "phone/restricted": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-restricted-phone.png",
        "simplicity": "A short explanation replaces the unavailable setup action.",
        "visual": "The guidance wraps within the content column.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "phone/connect": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/remount-mobile/settings-mobile-workspace--78d9b-e-and-refreshes-after-setup-mobile-chrome/home-connect.png",
        "simplicity": "The primary action goes directly to agent setup.",
        "visual": "The muted description separates heading and action.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "phone/ready": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/remount-mobile/settings-mobile-workspace--78d9b-e-and-refreshes-after-setup-mobile-chrome/home-ready.png",
        "simplicity": "Returning from agent setup reveals the composer.",
        "visual": "The heading and input fit within the available width.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      }
    },
    "resolution": "Rechecked loading and delivery after preserving in-flight requests across remounts."
  }
]
```

## Previous delivery verification

```json
[
  {
    "id": "send",
    "attempt": 1,
    "revision": "e5c6f26369e421bea11175fc4ca709786b748df6",
    "digest": "2e9b5fe594e7194723accc820a46fb7e8dc579153982518a53718fc9a51d896c",
    "verdict": "pass",
    "observed": "Opening a recent conversation during an upload preserved the file. Leaving Home before the start response delivered one opening message and cleared the draft. Rejection restored desktop focus and kept the text and file. Retry after a lost response kept one session and one message.",
    "evidence": [
      "/root/.cache/kdev-control/runs/blank-home/integrated-review.log",
      "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry.log",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome-retry.log",
      "/root/.cache/kdev-control/runs/blank-home/follow/auth.log",
      "/root/.cache/kdev-control/runs/blank-home/late.log",
      "/root/.cache/kdev-control/runs/blank-home/late-types.log",
      "/root/.cache/kdev-control/runs/blank-home/red-before.log",
      "/root/.cache/kdev-control/runs/blank-home/red-review.log",
      "/root/.cache/kdev-control/runs/blank-home/follow-focus.log",
      "/root/.cache/kdev-control/runs/blank-home/follow/home-true.json",
      "/root/.cache/kdev-control/runs/blank-home/follow/home-false.json",
      "/root/.cache/kdev-control/runs/blank-home/follow/parent-true.json",
      "/root/.cache/kdev-control/runs/blank-home/follow/parent-false.json",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/1440-light-ready.png",
      "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry/settings-workspace-apps-ho-1b1f5-h-the-same-chat-and-message-chromium/home-keyboard.png",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/1440-light-sending.png",
      "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry/settings-workspace-apps-ho-1b1f5-h-the-same-chat-and-message-chromium/home-retry.png",
      "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry/settings-workspace-apps-ho-1b1f5-h-the-same-chat-and-message-chromium/home-session.png",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/390-light-ready.png",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome-retry/settings-mobile-workspace--89b99-h-the-same-chat-and-message-mobile-chrome/home-keyboard.png",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/390-light-sending.png",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome-retry/settings-mobile-workspace--89b99-h-the-same-chat-and-message-mobile-chrome/home-retry.png",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome-retry/settings-mobile-workspace--89b99-h-the-same-chat-and-message-mobile-chrome/home-session.png",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/1440-light-recent.png",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/390-light-recent.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/blank-home/integrated-review.log": "49fa4cfba091560139055fba026e953572f4826c67dfa50dcbbed70c2b9c9f96",
      "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry.log": "cc07dca38d911391ea28413d673de6a28c9a3a1e59693fb78bcd7446768f035d",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome-retry.log": "57f468e20f3fa5fe4e756700b5bb48acc1fb5358c2602bc7b83734ec249c3d0f",
      "/root/.cache/kdev-control/runs/blank-home/follow/auth.log": "77ff270e340c2e590d251c0d63f8228c48af937be945428686c3c8ad736c5b68",
      "/root/.cache/kdev-control/runs/blank-home/late.log": "032d68b57c9e0eb5a2866f2fc109905134fcc718292942006d78afd1700f6f30",
      "/root/.cache/kdev-control/runs/blank-home/late-types.log": "0cb3329a11ac7e4301fcdca9d849fe4c63f57fa6f1a87650a215056ac3712b18",
      "/root/.cache/kdev-control/runs/blank-home/red-before.log": "7cb7b63092c0d9deea5ca92f1dca121cb1176a157bdc6122d79c894a3904359a",
      "/root/.cache/kdev-control/runs/blank-home/red-review.log": "c009291b1b7f76bd21fcc05caed50ed1194671dfcb48cee745f33bc99a9f3cc8",
      "/root/.cache/kdev-control/runs/blank-home/follow-focus.log": "8ed8316356cdc5c8a8e974c1198d146279c91572d6e8be34cf59d7992485a5b1",
      "/root/.cache/kdev-control/runs/blank-home/follow/home-true.json": "c2e04e706a99cd9d6fca495a0fe1f5cc2fde54d8833f64a233e1ed52d1b12606",
      "/root/.cache/kdev-control/runs/blank-home/follow/home-false.json": "5b0d88189c09ffc83d285f09f4312eacc55ba00e561202e7e840caa1ee66f9ec",
      "/root/.cache/kdev-control/runs/blank-home/follow/parent-true.json": "ecfab7ba63da588e8ef262b6cae37a2997e523e47cdb5d4502f28ee1d355225b",
      "/root/.cache/kdev-control/runs/blank-home/follow/parent-false.json": "d8771636dc5df74cded4b685c2f30337c37cb140f9d7c8cdeda9cbd7b5532101",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/1440-light-ready.png": "e1bb04f1ed06a50900a72b749fcf79e175beaa9dc0adfcf0188852594b8e41c5",
      "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry/settings-workspace-apps-ho-1b1f5-h-the-same-chat-and-message-chromium/home-keyboard.png": "90fbc850a1459c3037053493254f77eb2217ea286fbb4a7d461f6d57e2cf7e81",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/1440-light-sending.png": "7f0f3e2c9261f9584bc7ead1f9d6c8fa5610ae5fd9e1e74c4c83b278e29ab8dd",
      "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry/settings-workspace-apps-ho-1b1f5-h-the-same-chat-and-message-chromium/home-retry.png": "cb0c69bf32d4682ca4194e01b4dd0e9687484aa1228df88a5372863d6dd514b1",
      "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry/settings-workspace-apps-ho-1b1f5-h-the-same-chat-and-message-chromium/home-session.png": "0cdb587a1b34a125ab29951d335b9815ba3635bef723a71f30d8d77fde2d8b4c",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/390-light-ready.png": "386a4f6ffbcb69ca30e991c7c94315107c33b86a195fa302392ec575c899abed",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome-retry/settings-mobile-workspace--89b99-h-the-same-chat-and-message-mobile-chrome/home-keyboard.png": "4ec6aa5049fb2a8ec4da58772b598d194b69f2a169602ee4077226cd510338a6",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/390-light-sending.png": "071e038d0e25fb0868aa0c959ed305729e6a810f36b3bcb514ace104044fac85",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome-retry/settings-mobile-workspace--89b99-h-the-same-chat-and-message-mobile-chrome/home-retry.png": "59bb2e981fd2488e812c120ced719a6199858ee26500d801cb5a192083255ab6",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome-retry/settings-mobile-workspace--89b99-h-the-same-chat-and-message-mobile-chrome/home-session.png": "3de4596d69819401d44ef5b050b10fbe28721a2de9a04b2cb1db78e491682085",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/1440-light-recent.png": "ad8fe81ffcac70defda39b06671ae1a31cbbed018f780ddb5c9d0e4fa1c0cef4",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/390-light-recent.png": "1b9d331888ad6b539f07b9f1e9c404a634d6872613bd753380ed278ac72705e4"
    },
    "review": {
      "desktop/composer": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/candidate-captures/1440-light-ready.png",
        "simplicity": "One input starts the chat directly.",
        "visual": "The heading aligns with the centre of the unified composer.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "desktop/keyboard": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry/settings-workspace-apps-ho-1b1f5-h-the-same-chat-and-message-chromium/home-keyboard.png",
        "simplicity": "The input is reachable without opening a dialog.",
        "visual": "Desktop focus is visible. The phone input clears the simulated keyboard.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "desktop/pending": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/candidate-captures/1440-light-sending.png",
        "simplicity": "The pending state blocks further submissions.",
        "visual": "Dimmed controls retain their positions inside the border.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "desktop/retry": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry/settings-workspace-apps-ho-1b1f5-h-the-same-chat-and-message-chromium/home-retry.png",
        "simplicity": "The retained draft can be retried in place.",
        "visual": "Recovery controls and message remain legible together.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "desktop/session": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry/settings-workspace-apps-ho-1b1f5-h-the-same-chat-and-message-chromium/home-session.png",
        "simplicity": "The accepted message opens directly in Quick Chat.",
        "visual": "The opening message is visible in the conversation.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "phone/composer": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/candidate-captures/390-light-ready.png",
        "simplicity": "One input starts the chat directly.",
        "visual": "The heading aligns with the centre of the unified composer.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "phone/keyboard": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome-retry/settings-mobile-workspace--89b99-h-the-same-chat-and-message-mobile-chrome/home-keyboard.png",
        "simplicity": "The input is reachable without opening a dialog.",
        "visual": "Desktop focus is visible. The phone input clears the simulated keyboard.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "phone/pending": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/candidate-captures/390-light-sending.png",
        "simplicity": "The pending state blocks further submissions.",
        "visual": "Dimmed controls retain their positions inside the border.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "phone/retry": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome-retry/settings-mobile-workspace--89b99-h-the-same-chat-and-message-mobile-chrome/home-retry.png",
        "simplicity": "The retained draft can be retried in place.",
        "visual": "Recovery controls and message remain legible together.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "phone/session": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome-retry/settings-mobile-workspace--89b99-h-the-same-chat-and-message-mobile-chrome/home-session.png",
        "simplicity": "The accepted message opens directly in Quick Chat.",
        "visual": "The opening message is visible in the conversation.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "desktop/recent": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/candidate-captures/1440-light-recent.png",
        "simplicity": "Three rows reopen sessions without an extra menu.",
        "visual": "The long title truncates before the time column.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "phone/recent": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/candidate-captures/390-light-recent.png",
        "simplicity": "Three rows reopen sessions without an extra menu.",
        "visual": "The long title truncates before the time column.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      }
    }
  },
  {
    "id": "connect",
    "attempt": 1,
    "revision": "e5c6f26369e421bea11175fc4ca709786b748df6",
    "digest": "2e9b5fe594e7194723accc820a46fb7e8dc579153982518a53718fc9a51d896c",
    "verdict": "pass",
    "observed": "Agent loading, retry, restricted access, setup and return passed on desktop and phone. A viewer with no remaining workspace saw the creation route.",
    "evidence": [
      "/root/.cache/kdev-control/runs/blank-home/integrated-review.log",
      "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry.log",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome-retry.log",
      "/root/.cache/kdev-control/runs/blank-home/follow/auth.log",
      "/root/.cache/kdev-control/runs/blank-home/late.log",
      "/root/.cache/kdev-control/runs/blank-home/late-types.log",
      "/root/.cache/kdev-control/runs/blank-home/follow/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/no-workspace-desktop.png",
      "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry/settings-workspace-apps-ho-18379-e-and-refreshes-after-setup-chromium/home-loading.png",
      "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry/settings-workspace-apps-ho-18379-e-and-refreshes-after-setup-chromium/home-error.png",
      "/root/.cache/kdev-control/runs/blank-home/follow/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-restricted-desktop.png",
      "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry/settings-workspace-apps-ho-18379-e-and-refreshes-after-setup-chromium/home-connect.png",
      "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry/settings-workspace-apps-ho-18379-e-and-refreshes-after-setup-chromium/home-ready.png",
      "/root/.cache/kdev-control/runs/blank-home/follow/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/no-workspace-phone.png",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome-retry/settings-mobile-workspace--78d9b-e-and-refreshes-after-setup-mobile-chrome/home-loading.png",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome-retry/settings-mobile-workspace--78d9b-e-and-refreshes-after-setup-mobile-chrome/home-error.png",
      "/root/.cache/kdev-control/runs/blank-home/follow/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-restricted-phone.png",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome-retry/settings-mobile-workspace--78d9b-e-and-refreshes-after-setup-mobile-chrome/home-connect.png",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome-retry/settings-mobile-workspace--78d9b-e-and-refreshes-after-setup-mobile-chrome/home-ready.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/blank-home/integrated-review.log": "49fa4cfba091560139055fba026e953572f4826c67dfa50dcbbed70c2b9c9f96",
      "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry.log": "cc07dca38d911391ea28413d673de6a28c9a3a1e59693fb78bcd7446768f035d",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome-retry.log": "57f468e20f3fa5fe4e756700b5bb48acc1fb5358c2602bc7b83734ec249c3d0f",
      "/root/.cache/kdev-control/runs/blank-home/follow/auth.log": "77ff270e340c2e590d251c0d63f8228c48af937be945428686c3c8ad736c5b68",
      "/root/.cache/kdev-control/runs/blank-home/late.log": "032d68b57c9e0eb5a2866f2fc109905134fcc718292942006d78afd1700f6f30",
      "/root/.cache/kdev-control/runs/blank-home/late-types.log": "0cb3329a11ac7e4301fcdca9d849fe4c63f57fa6f1a87650a215056ac3712b18",
      "/root/.cache/kdev-control/runs/blank-home/follow/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/no-workspace-desktop.png": "498dfab3dbbb255a86919ac88dc511f0c3630ef8936c11e2cfb162e1bd589d9d",
      "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry/settings-workspace-apps-ho-18379-e-and-refreshes-after-setup-chromium/home-loading.png": "962b39fc33c4d5cb3e1702cbada3351f6f7b682216477b3b05dd3c1572d6396e",
      "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry/settings-workspace-apps-ho-18379-e-and-refreshes-after-setup-chromium/home-error.png": "eec74ab72e731354faf146bb4fbf2aefb212ca5a4096e25bd1b03c1ee4ce08f6",
      "/root/.cache/kdev-control/runs/blank-home/follow/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-restricted-desktop.png": "d6726ca8fcc8af851649001427d58490b0185bcbe106e690a21cfd4b6ff69130",
      "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry/settings-workspace-apps-ho-18379-e-and-refreshes-after-setup-chromium/home-connect.png": "1baa0901456117c0fbfb2c07d7c0bd187980c449b9587ea5338a3404f18da5e1",
      "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry/settings-workspace-apps-ho-18379-e-and-refreshes-after-setup-chromium/home-ready.png": "90fbc850a1459c3037053493254f77eb2217ea286fbb4a7d461f6d57e2cf7e81",
      "/root/.cache/kdev-control/runs/blank-home/follow/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/no-workspace-phone.png": "8e203a576a9ee2c08f74fdf44653141dfb5d6cdcab04b080c531795f8dbb038f",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome-retry/settings-mobile-workspace--78d9b-e-and-refreshes-after-setup-mobile-chrome/home-loading.png": "2cd3006afa6f2266a125533914352b4679c7fc8f7bae2982fcc964694d930bb9",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome-retry/settings-mobile-workspace--78d9b-e-and-refreshes-after-setup-mobile-chrome/home-error.png": "40ccfe8ff782adca5e4daece9173ce1260b7b6235b0a0dea5dbee1371db65352",
      "/root/.cache/kdev-control/runs/blank-home/follow/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-restricted-phone.png": "f152f07e7ede7fc831b3c0b6e2f4af5ffee0b95f99c815939c524ffbeb33b972",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome-retry/settings-mobile-workspace--78d9b-e-and-refreshes-after-setup-mobile-chrome/home-connect.png": "970511e795253e99ecabfc48589dca6b7ff9ee3fea937e33991bd44f8dcdac7d",
      "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome-retry/settings-mobile-workspace--78d9b-e-and-refreshes-after-setup-mobile-chrome/home-ready.png": "ea237d4718875d72a17d8d401c17f560d6c4e8aa769dcc13e0d9c7957e8cb6b3"
    },
    "review": {
      "desktop/no-workspace": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/follow/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/no-workspace-desktop.png",
        "simplicity": "One action opens workspace creation.",
        "visual": "The creation prompt is centred in the available area.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "desktop/loading": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry/settings-workspace-apps-ho-18379-e-and-refreshes-after-setup-chromium/home-loading.png",
        "simplicity": "One placeholder reserves the input area.",
        "visual": "The skeleton follows the size and position of the input.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "desktop/error": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry/settings-workspace-apps-ho-18379-e-and-refreshes-after-setup-chromium/home-error.png",
        "simplicity": "A single action retries the agent read.",
        "visual": "The outline action is visible below the heading.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "desktop/restricted": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/follow/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-restricted-desktop.png",
        "simplicity": "A short explanation replaces the unavailable setup action.",
        "visual": "The guidance wraps within the content column.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "desktop/connect": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry/settings-workspace-apps-ho-18379-e-and-refreshes-after-setup-chromium/home-connect.png",
        "simplicity": "The primary action goes directly to agent setup.",
        "visual": "The muted description separates heading and action.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "desktop/ready": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/follow/chromium-retry/settings-workspace-apps-ho-18379-e-and-refreshes-after-setup-chromium/home-ready.png",
        "simplicity": "Returning from agent setup reveals the composer.",
        "visual": "The heading and input fit within the available width.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "phone/no-workspace": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/follow/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/no-workspace-phone.png",
        "simplicity": "One action opens workspace creation.",
        "visual": "The creation prompt is centred in the available area.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "phone/loading": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome-retry/settings-mobile-workspace--78d9b-e-and-refreshes-after-setup-mobile-chrome/home-loading.png",
        "simplicity": "One placeholder reserves the input area.",
        "visual": "The skeleton follows the size and position of the input.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "phone/error": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome-retry/settings-mobile-workspace--78d9b-e-and-refreshes-after-setup-mobile-chrome/home-error.png",
        "simplicity": "A single action retries the agent read.",
        "visual": "The outline action is visible below the heading.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "phone/restricted": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/follow/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-restricted-phone.png",
        "simplicity": "A short explanation replaces the unavailable setup action.",
        "visual": "The guidance wraps within the content column.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "phone/connect": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome-retry/settings-mobile-workspace--78d9b-e-and-refreshes-after-setup-mobile-chrome/home-connect.png",
        "simplicity": "The primary action goes directly to agent setup.",
        "visual": "The muted description separates heading and action.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "phone/ready": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/follow/mobile-chrome-retry/settings-mobile-workspace--78d9b-e-and-refreshes-after-setup-mobile-chrome/home-ready.png",
        "simplicity": "Returning from agent setup reveals the composer.",
        "visual": "The heading and input fit within the available width.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      }
    }
  },
  {
    "id": "send",
    "attempt": 2,
    "revision": "79bec384b4078507dae47d2bd82c4fc5ddb4ef76",
    "digest": "85b1ca329414413f57a039b6b20685476ae0ed5a82fb04472165d857da7b5c14",
    "verdict": "pass",
    "observed": "The server recorded one session and one opening message after a lost reply and after leaving Home during creation. Settings and the previously opened chat stayed in view. Escape dismissed the pending opening. A workspace switch and tab closure preserved delivery. Desktop rejection restored focus and phone rejection left the editor unfocused. The draft retained late uploads.",
    "evidence": [
      "/root/.cache/kdev-control/runs/blank-home/direct/unit.log",
      "/root/.cache/kdev-control/runs/blank-home/direct/chromium.log",
      "/root/.cache/kdev-control/runs/blank-home/direct/mobile-chrome.log",
      "/root/.cache/kdev-control/runs/blank-home/direct/auth.log",
      "/root/.cache/kdev-control/runs/blank-home/ownership-red.log",
      "/root/.cache/kdev-control/runs/blank-home/pre-review-red.log",
      "/root/.cache/kdev-control/runs/blank-home/pre-review-red-browser.log",
      "/root/.cache/kdev-control/runs/blank-home/small-red.log",
      "/root/.cache/kdev-control/runs/blank-home/small-green.log",
      "/root/.cache/kdev-control/runs/blank-home/direct-go.log",
      "/root/.cache/kdev-control/runs/blank-home/direct/home-false.json",
      "/root/.cache/kdev-control/runs/blank-home/direct/home-true.json",
      "/root/.cache/kdev-control/runs/blank-home/direct/parent-false.json",
      "/root/.cache/kdev-control/runs/blank-home/direct/parent-true.json",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/1440-light-ready.png",
      "/root/.cache/kdev-control/runs/blank-home/direct/chromium/settings-workspace-apps-ho-1b1f5-h-the-same-chat-and-message-chromium/home-keyboard.png",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/1440-light-sending.png",
      "/root/.cache/kdev-control/runs/blank-home/direct/chromium/settings-workspace-apps-ho-1b1f5-h-the-same-chat-and-message-chromium/home-retry.png",
      "/root/.cache/kdev-control/runs/blank-home/direct/chromium/settings-workspace-apps-ho-1b1f5-h-the-same-chat-and-message-chromium/home-session.png",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/390-light-ready.png",
      "/root/.cache/kdev-control/runs/blank-home/direct/mobile-chrome/settings-mobile-workspace--89b99-h-the-same-chat-and-message-mobile-chrome/home-keyboard.png",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/390-light-sending.png",
      "/root/.cache/kdev-control/runs/blank-home/direct/mobile-chrome/settings-mobile-workspace--89b99-h-the-same-chat-and-message-mobile-chrome/home-retry.png",
      "/root/.cache/kdev-control/runs/blank-home/direct/mobile-chrome/settings-mobile-workspace--89b99-h-the-same-chat-and-message-mobile-chrome/home-session.png",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/1440-light-recent.png",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/390-light-recent.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/blank-home/direct/unit.log": "4e6073823239f90d2160e5cac4c071ec7baa37f66e49eaf4e4403f804bf93aa4",
      "/root/.cache/kdev-control/runs/blank-home/direct/chromium.log": "2a40045af97cea35d45688b3b9cf5da7428a79b03b33c35b335c765df8c7a97f",
      "/root/.cache/kdev-control/runs/blank-home/direct/mobile-chrome.log": "619fc4aaae981631fe09202a34967959415e96c46281a764a4ed5ba8bc7acdbc",
      "/root/.cache/kdev-control/runs/blank-home/direct/auth.log": "4a10d288a778e7d105e107a0e523ec8d937f0856081d08ac92fd184d83affe11",
      "/root/.cache/kdev-control/runs/blank-home/ownership-red.log": "67d01a341fdad8c6401c650f52ca95b2383bf159843d988e43175da109489374",
      "/root/.cache/kdev-control/runs/blank-home/pre-review-red.log": "2f393c8ff0bb26a273bd84cb53b3f0d7bf32dbfe80bbb91e067bd3733d067adb",
      "/root/.cache/kdev-control/runs/blank-home/pre-review-red-browser.log": "3fe85e40495344e46616664403fb1976a3018bdbdbb8e0859846421cdeea5039",
      "/root/.cache/kdev-control/runs/blank-home/small-red.log": "7b50a0b180f5ef280a076a87ad687c63fb43abf92b32c641b3f44e84cd0b24fe",
      "/root/.cache/kdev-control/runs/blank-home/small-green.log": "296a177293df9a0667cee7f770f2a188efd281bd1055cf4febea1c825547f674",
      "/root/.cache/kdev-control/runs/blank-home/direct-go.log": "f161190f795f1db1b3534816e2a48199979193a12bf08900feaf83f6e74e8c51",
      "/root/.cache/kdev-control/runs/blank-home/direct/home-false.json": "e0e303d3cdc64c8a8e4090548c314cf5f4f8b4dfd5f87e0c74130d2af79de9a3",
      "/root/.cache/kdev-control/runs/blank-home/direct/home-true.json": "6a32f33f78a7a8460eadedc392a6f5234975bcee3358ed2d93b8f5d32c6eacd9",
      "/root/.cache/kdev-control/runs/blank-home/direct/parent-false.json": "69fc689932b3a6844da28c6e592705899fcb3581e92b343533f31df9ae1ae92e",
      "/root/.cache/kdev-control/runs/blank-home/direct/parent-true.json": "1f92d06719d323a699f46609a569aac02581bc216048ba82f09e601ab0a38fac",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/1440-light-ready.png": "e1bb04f1ed06a50900a72b749fcf79e175beaa9dc0adfcf0188852594b8e41c5",
      "/root/.cache/kdev-control/runs/blank-home/direct/chromium/settings-workspace-apps-ho-1b1f5-h-the-same-chat-and-message-chromium/home-keyboard.png": "90fbc850a1459c3037053493254f77eb2217ea286fbb4a7d461f6d57e2cf7e81",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/1440-light-sending.png": "7f0f3e2c9261f9584bc7ead1f9d6c8fa5610ae5fd9e1e74c4c83b278e29ab8dd",
      "/root/.cache/kdev-control/runs/blank-home/direct/chromium/settings-workspace-apps-ho-1b1f5-h-the-same-chat-and-message-chromium/home-retry.png": "cb0c69bf32d4682ca4194e01b4dd0e9687484aa1228df88a5372863d6dd514b1",
      "/root/.cache/kdev-control/runs/blank-home/direct/chromium/settings-workspace-apps-ho-1b1f5-h-the-same-chat-and-message-chromium/home-session.png": "b7c7728817cd3c24220ef138d5963bd7b6f85d22e5b068bca9a3665a447c9369",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/390-light-ready.png": "386a4f6ffbcb69ca30e991c7c94315107c33b86a195fa302392ec575c899abed",
      "/root/.cache/kdev-control/runs/blank-home/direct/mobile-chrome/settings-mobile-workspace--89b99-h-the-same-chat-and-message-mobile-chrome/home-keyboard.png": "4ec6aa5049fb2a8ec4da58772b598d194b69f2a169602ee4077226cd510338a6",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/390-light-sending.png": "071e038d0e25fb0868aa0c959ed305729e6a810f36b3bcb514ace104044fac85",
      "/root/.cache/kdev-control/runs/blank-home/direct/mobile-chrome/settings-mobile-workspace--89b99-h-the-same-chat-and-message-mobile-chrome/home-retry.png": "59bb2e981fd2488e812c120ced719a6199858ee26500d801cb5a192083255ab6",
      "/root/.cache/kdev-control/runs/blank-home/direct/mobile-chrome/settings-mobile-workspace--89b99-h-the-same-chat-and-message-mobile-chrome/home-session.png": "1a75880c31410c2b9bb2c8cae99e5e2e481007ea6f10077c21d2235966c88bcf",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/1440-light-recent.png": "ad8fe81ffcac70defda39b06671ae1a31cbbed018f780ddb5c9d0e4fa1c0cef4",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/390-light-recent.png": "1b9d331888ad6b539f07b9f1e9c404a634d6872613bd753380ed278ac72705e4"
    },
    "review": {
      "desktop/composer": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/candidate-captures/1440-light-ready.png",
        "simplicity": "One input starts the chat directly.",
        "visual": "The heading aligns with the centre of the unified composer.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "desktop/keyboard": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/chromium/settings-workspace-apps-ho-1b1f5-h-the-same-chat-and-message-chromium/home-keyboard.png",
        "simplicity": "The input is reachable without opening a dialog.",
        "visual": "Desktop focus is visible. The phone input clears the simulated keyboard.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "desktop/pending": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/candidate-captures/1440-light-sending.png",
        "simplicity": "The pending state blocks further submissions.",
        "visual": "Dimmed controls retain their positions inside the border.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "desktop/retry": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/chromium/settings-workspace-apps-ho-1b1f5-h-the-same-chat-and-message-chromium/home-retry.png",
        "simplicity": "The retained draft can be retried in place.",
        "visual": "Recovery controls and message remain legible together.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "desktop/session": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/chromium/settings-workspace-apps-ho-1b1f5-h-the-same-chat-and-message-chromium/home-session.png",
        "simplicity": "The accepted message opens directly in Quick Chat.",
        "visual": "The opening message is visible in the conversation.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "phone/composer": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/candidate-captures/390-light-ready.png",
        "simplicity": "One input starts the chat directly.",
        "visual": "The heading aligns with the centre of the unified composer.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "phone/keyboard": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/mobile-chrome/settings-mobile-workspace--89b99-h-the-same-chat-and-message-mobile-chrome/home-keyboard.png",
        "simplicity": "The input is reachable without opening a dialog.",
        "visual": "Desktop focus is visible. The phone input clears the simulated keyboard.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "phone/pending": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/candidate-captures/390-light-sending.png",
        "simplicity": "The pending state blocks further submissions.",
        "visual": "Dimmed controls retain their positions inside the border.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "phone/retry": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/mobile-chrome/settings-mobile-workspace--89b99-h-the-same-chat-and-message-mobile-chrome/home-retry.png",
        "simplicity": "The retained draft can be retried in place.",
        "visual": "Recovery controls and message remain legible together.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "phone/session": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/mobile-chrome/settings-mobile-workspace--89b99-h-the-same-chat-and-message-mobile-chrome/home-session.png",
        "simplicity": "The accepted message opens directly in Quick Chat.",
        "visual": "The opening message is visible in the conversation.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "desktop/recent": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/candidate-captures/1440-light-recent.png",
        "simplicity": "Three rows reopen sessions without an extra menu.",
        "visual": "The long title truncates before the time column.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "phone/recent": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/candidate-captures/390-light-recent.png",
        "simplicity": "Three rows reopen sessions without an extra menu.",
        "visual": "The long title truncates before the time column.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      }
    },
    "resolution": "Rechecked after integrating the Kanban fixes and submitting Home messages with creation."
  },
  {
    "id": "connect",
    "attempt": 2,
    "revision": "79bec384b4078507dae47d2bd82c4fc5ddb4ef76",
    "digest": "85b1ca329414413f57a039b6b20685476ae0ed5a82fb04472165d857da7b5c14",
    "verdict": "pass",
    "observed": "Desktop and phone matched main on a new installation. A viewer who lost the last membership could create a workspace. Agent setup, return, restricted access and retry passed. A failed refresh retained a usable composer.",
    "evidence": [
      "/root/.cache/kdev-control/runs/blank-home/direct/unit.log",
      "/root/.cache/kdev-control/runs/blank-home/direct/chromium.log",
      "/root/.cache/kdev-control/runs/blank-home/direct/mobile-chrome.log",
      "/root/.cache/kdev-control/runs/blank-home/direct/auth.log",
      "/root/.cache/kdev-control/runs/blank-home/first-run/before-onboarding/1440-light.png",
      "/root/.cache/kdev-control/runs/blank-home/first-run/before-onboarding/390-dark.png",
      "/root/.cache/kdev-control/runs/blank-home/first-run/current-main/1440-light.png",
      "/root/.cache/kdev-control/runs/blank-home/first-run/current-main/390-dark.png",
      "/root/.cache/kdev-control/runs/blank-home/direct/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/no-workspace-desktop.png",
      "/root/.cache/kdev-control/runs/blank-home/direct/chromium/settings-workspace-apps-ho-18379-e-and-refreshes-after-setup-chromium/home-loading.png",
      "/root/.cache/kdev-control/runs/blank-home/direct/chromium/settings-workspace-apps-ho-18379-e-and-refreshes-after-setup-chromium/home-error.png",
      "/root/.cache/kdev-control/runs/blank-home/direct/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-restricted-desktop.png",
      "/root/.cache/kdev-control/runs/blank-home/direct/chromium/settings-workspace-apps-ho-18379-e-and-refreshes-after-setup-chromium/home-connect.png",
      "/root/.cache/kdev-control/runs/blank-home/direct/chromium/settings-workspace-apps-ho-18379-e-and-refreshes-after-setup-chromium/home-ready.png",
      "/root/.cache/kdev-control/runs/blank-home/direct/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/no-workspace-phone.png",
      "/root/.cache/kdev-control/runs/blank-home/direct/mobile-chrome/settings-mobile-workspace--78d9b-e-and-refreshes-after-setup-mobile-chrome/home-loading.png",
      "/root/.cache/kdev-control/runs/blank-home/direct/mobile-chrome/settings-mobile-workspace--78d9b-e-and-refreshes-after-setup-mobile-chrome/home-error.png",
      "/root/.cache/kdev-control/runs/blank-home/direct/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-restricted-phone.png",
      "/root/.cache/kdev-control/runs/blank-home/direct/mobile-chrome/settings-mobile-workspace--78d9b-e-and-refreshes-after-setup-mobile-chrome/home-connect.png",
      "/root/.cache/kdev-control/runs/blank-home/direct/mobile-chrome/settings-mobile-workspace--78d9b-e-and-refreshes-after-setup-mobile-chrome/home-ready.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/blank-home/direct/unit.log": "4e6073823239f90d2160e5cac4c071ec7baa37f66e49eaf4e4403f804bf93aa4",
      "/root/.cache/kdev-control/runs/blank-home/direct/chromium.log": "2a40045af97cea35d45688b3b9cf5da7428a79b03b33c35b335c765df8c7a97f",
      "/root/.cache/kdev-control/runs/blank-home/direct/mobile-chrome.log": "619fc4aaae981631fe09202a34967959415e96c46281a764a4ed5ba8bc7acdbc",
      "/root/.cache/kdev-control/runs/blank-home/direct/auth.log": "4a10d288a778e7d105e107a0e523ec8d937f0856081d08ac92fd184d83affe11",
      "/root/.cache/kdev-control/runs/blank-home/first-run/before-onboarding/1440-light.png": "a5de919b3953d26f2206e2a6415a38eb38becb95a7f8f30875ec04d63b06f79c",
      "/root/.cache/kdev-control/runs/blank-home/first-run/before-onboarding/390-dark.png": "e4910e78823ccb2a196c1d798e260aed39ec9bbdb97b69b74a185ac6cd7662c0",
      "/root/.cache/kdev-control/runs/blank-home/first-run/current-main/1440-light.png": "a5de919b3953d26f2206e2a6415a38eb38becb95a7f8f30875ec04d63b06f79c",
      "/root/.cache/kdev-control/runs/blank-home/first-run/current-main/390-dark.png": "e4910e78823ccb2a196c1d798e260aed39ec9bbdb97b69b74a185ac6cd7662c0",
      "/root/.cache/kdev-control/runs/blank-home/direct/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/no-workspace-desktop.png": "c1729812936a1c904c91e0293354d0e2505c2d3d26c9d60838f069e158aeb4dd",
      "/root/.cache/kdev-control/runs/blank-home/direct/chromium/settings-workspace-apps-ho-18379-e-and-refreshes-after-setup-chromium/home-loading.png": "962b39fc33c4d5cb3e1702cbada3351f6f7b682216477b3b05dd3c1572d6396e",
      "/root/.cache/kdev-control/runs/blank-home/direct/chromium/settings-workspace-apps-ho-18379-e-and-refreshes-after-setup-chromium/home-error.png": "eec74ab72e731354faf146bb4fbf2aefb212ca5a4096e25bd1b03c1ee4ce08f6",
      "/root/.cache/kdev-control/runs/blank-home/direct/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-restricted-desktop.png": "d6726ca8fcc8af851649001427d58490b0185bcbe106e690a21cfd4b6ff69130",
      "/root/.cache/kdev-control/runs/blank-home/direct/chromium/settings-workspace-apps-ho-18379-e-and-refreshes-after-setup-chromium/home-connect.png": "1baa0901456117c0fbfb2c07d7c0bd187980c449b9587ea5338a3404f18da5e1",
      "/root/.cache/kdev-control/runs/blank-home/direct/chromium/settings-workspace-apps-ho-18379-e-and-refreshes-after-setup-chromium/home-ready.png": "90fbc850a1459c3037053493254f77eb2217ea286fbb4a7d461f6d57e2cf7e81",
      "/root/.cache/kdev-control/runs/blank-home/direct/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/no-workspace-phone.png": "8e203a576a9ee2c08f74fdf44653141dfb5d6cdcab04b080c531795f8dbb038f",
      "/root/.cache/kdev-control/runs/blank-home/direct/mobile-chrome/settings-mobile-workspace--78d9b-e-and-refreshes-after-setup-mobile-chrome/home-loading.png": "2cd3006afa6f2266a125533914352b4679c7fc8f7bae2982fcc964694d930bb9",
      "/root/.cache/kdev-control/runs/blank-home/direct/mobile-chrome/settings-mobile-workspace--78d9b-e-and-refreshes-after-setup-mobile-chrome/home-error.png": "40ccfe8ff782adca5e4daece9173ce1260b7b6235b0a0dea5dbee1371db65352",
      "/root/.cache/kdev-control/runs/blank-home/direct/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-restricted-phone.png": "f152f07e7ede7fc831b3c0b6e2f4af5ffee0b95f99c815939c524ffbeb33b972",
      "/root/.cache/kdev-control/runs/blank-home/direct/mobile-chrome/settings-mobile-workspace--78d9b-e-and-refreshes-after-setup-mobile-chrome/home-connect.png": "970511e795253e99ecabfc48589dca6b7ff9ee3fea937e33991bd44f8dcdac7d",
      "/root/.cache/kdev-control/runs/blank-home/direct/mobile-chrome/settings-mobile-workspace--78d9b-e-and-refreshes-after-setup-mobile-chrome/home-ready.png": "ea237d4718875d72a17d8d401c17f560d6c4e8aa769dcc13e0d9c7957e8cb6b3"
    },
    "review": {
      "desktop/no-workspace": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/no-workspace-desktop.png",
        "simplicity": "One action opens workspace creation.",
        "visual": "The creation prompt is centred in the available area.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "desktop/loading": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/chromium/settings-workspace-apps-ho-18379-e-and-refreshes-after-setup-chromium/home-loading.png",
        "simplicity": "One placeholder reserves the input area.",
        "visual": "The skeleton follows the size and position of the input.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "desktop/error": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/chromium/settings-workspace-apps-ho-18379-e-and-refreshes-after-setup-chromium/home-error.png",
        "simplicity": "A single action retries the agent read.",
        "visual": "The outline action is visible below the heading.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "desktop/restricted": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-restricted-desktop.png",
        "simplicity": "A short explanation replaces the unavailable setup action.",
        "visual": "The guidance wraps within the content column.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "desktop/connect": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/chromium/settings-workspace-apps-ho-18379-e-and-refreshes-after-setup-chromium/home-connect.png",
        "simplicity": "The primary action goes directly to agent setup.",
        "visual": "The muted description separates heading and action.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "desktop/ready": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/chromium/settings-workspace-apps-ho-18379-e-and-refreshes-after-setup-chromium/home-ready.png",
        "simplicity": "Returning from agent setup reveals the composer.",
        "visual": "The heading and input fit within the available width.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "phone/no-workspace": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/no-workspace-phone.png",
        "simplicity": "One action opens workspace creation.",
        "visual": "The creation prompt is centred in the available area.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "phone/loading": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/mobile-chrome/settings-mobile-workspace--78d9b-e-and-refreshes-after-setup-mobile-chrome/home-loading.png",
        "simplicity": "One placeholder reserves the input area.",
        "visual": "The skeleton follows the size and position of the input.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "phone/error": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/mobile-chrome/settings-mobile-workspace--78d9b-e-and-refreshes-after-setup-mobile-chrome/home-error.png",
        "simplicity": "A single action retries the agent read.",
        "visual": "The outline action is visible below the heading.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "phone/restricted": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-restricted-phone.png",
        "simplicity": "A short explanation replaces the unavailable setup action.",
        "visual": "The guidance wraps within the content column.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "phone/connect": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/mobile-chrome/settings-mobile-workspace--78d9b-e-and-refreshes-after-setup-mobile-chrome/home-connect.png",
        "simplicity": "The primary action goes directly to agent setup.",
        "visual": "The muted description separates heading and action.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "phone/ready": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/direct/mobile-chrome/settings-mobile-workspace--78d9b-e-and-refreshes-after-setup-mobile-chrome/home-ready.png",
        "simplicity": "Returning from agent setup reveals the composer.",
        "visual": "The heading and input fit within the available width.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      }
    },
    "resolution": "Rechecked after integrating the Kanban fixes and submitting Home messages with creation."
  }
]
```

## Earlier Home verification

```json
[
  {
    "id": "send",
    "attempt": 1,
    "revision": "a530fd82de9e5d43a5b94c493395d20cb115991d",
    "digest": "8b2faaa85556d3e414bce21732ba05056a717687ea930dcdedae17615a5fca16",
    "verdict": "pass",
    "observed": "A double click issued one start. After a lost response and reload, a retry returned the same creation and session IDs. Server readback found one session and one opening message. A rejected start retained the text and file. Closing a successful chat returned to an empty composer.",
    "evidence": [
      "/root/.cache/kdev-control/runs/blank-home/unit4.log",
      "/root/.cache/kdev-control/runs/blank-home/home-final.log",
      "/root/.cache/kdev-control/runs/blank-home/check4/chromium.log",
      "/root/.cache/kdev-control/runs/blank-home/check4/mobile-chrome.log",
      "/root/.cache/kdev-control/runs/blank-home/check4/auth.log",
      "/root/.cache/kdev-control/runs/blank-home/baseline4-true.json",
      "/root/.cache/kdev-control/runs/blank-home/baseline4-false.json",
      "/root/.cache/kdev-control/runs/blank-home/candidate-true.json",
      "/root/.cache/kdev-control/runs/blank-home/candidate-false.json",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/1440-light-ready.png",
      "/root/.cache/kdev-control/runs/blank-home/check4/chromium/settings-workspace-apps-ho-1b1f5-h-the-same-chat-and-message-chromium/home-keyboard.png",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/1440-light-sending.png",
      "/root/.cache/kdev-control/runs/blank-home/check4/chromium/settings-workspace-apps-ho-1b1f5-h-the-same-chat-and-message-chromium/home-retry.png",
      "/root/.cache/kdev-control/runs/blank-home/check4/chromium/settings-workspace-apps-ho-1b1f5-h-the-same-chat-and-message-chromium/home-session.png",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/390-light-ready.png",
      "/root/.cache/kdev-control/runs/blank-home/check4/mobile-chrome/settings-mobile-workspace--89b99-h-the-same-chat-and-message-mobile-chrome/home-keyboard.png",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/390-light-sending.png",
      "/root/.cache/kdev-control/runs/blank-home/check4/mobile-chrome/settings-mobile-workspace--89b99-h-the-same-chat-and-message-mobile-chrome/home-retry.png",
      "/root/.cache/kdev-control/runs/blank-home/check4/mobile-chrome/settings-mobile-workspace--89b99-h-the-same-chat-and-message-mobile-chrome/home-session.png",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/1440-light-recent.png",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/390-light-recent.png",
      "/root/.cache/kdev-control/runs/blank-home/mobile-before.log",
      "/root/.cache/kdev-control/runs/blank-home/alignment-before/390-dark-centres.json",
      "/root/.cache/kdev-control/runs/blank-home/alignment-before/390-light-centres.json",
      "/root/.cache/kdev-control/runs/blank-home/mobile-after.log",
      "/root/.cache/kdev-control/runs/blank-home/picker-green.log",
      "/root/.cache/kdev-control/runs/blank-home/alignment-after/390-dark-centres.json",
      "/root/.cache/kdev-control/runs/blank-home/alignment-after/390-light-centres.json",
      "/root/.cache/kdev-control/runs/blank-home/aligned-true.json",
      "/root/.cache/kdev-control/runs/blank-home/aligned-false.json",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/1440-light-choose.png",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/1440-light-long-label.png",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/1440-light-typed.png",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/1440-light-failed.png",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/1440-dark-choose.png",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/1440-dark-long-label.png",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/1440-dark-typed.png",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/1440-dark-failed.png",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/390-light-choose.png",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/390-light-long-label.png",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/390-light-typed.png",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/390-light-failed.png",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/390-dark-choose.png",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/390-dark-long-label.png",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/390-dark-typed.png",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/390-dark-failed.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/blank-home/unit4.log": "0fd30245bfdd446e40d378603fd2cbac2ba695bd614ea98bbe5c21d43e9197ee",
      "/root/.cache/kdev-control/runs/blank-home/home-final.log": "b18e7a6d8d70e47498078740746aae0bf8139fac6bd4b9b04eed2786e3715863",
      "/root/.cache/kdev-control/runs/blank-home/check4/chromium.log": "84db6643095fc5adf630ff8bcbd8476a7939601f2f500234aee30c7386ca4f4a",
      "/root/.cache/kdev-control/runs/blank-home/check4/mobile-chrome.log": "828e28e08237ea69dd8d5944e00a3160c6e8fc8b49c19f5ae9d16ce744874bbc",
      "/root/.cache/kdev-control/runs/blank-home/check4/auth.log": "311f2b9686c67e4bdae074a579bf7b719662899d05d28fb40d30cf9559c8ce75",
      "/root/.cache/kdev-control/runs/blank-home/baseline4-true.json": "8e7422a0a0ef02a28d04290ae098d708e09f83bf3076f3e95e3939d38a098575",
      "/root/.cache/kdev-control/runs/blank-home/baseline4-false.json": "55390deb2c97cb1dbdb837a7d87846fc22bcc3cfade2c9dec88c4c9a63b2292f",
      "/root/.cache/kdev-control/runs/blank-home/candidate-true.json": "dd14668ef98ba1e36f695e0e408226fb9fa0be1ad0f33fd6d78e90352e089083",
      "/root/.cache/kdev-control/runs/blank-home/candidate-false.json": "789ed53ebf0b575079d24f0d30a18380dcfce13d6506bd26fc6e1cae3ef6fd3d",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/1440-light-ready.png": "e1bb04f1ed06a50900a72b749fcf79e175beaa9dc0adfcf0188852594b8e41c5",
      "/root/.cache/kdev-control/runs/blank-home/check4/chromium/settings-workspace-apps-ho-1b1f5-h-the-same-chat-and-message-chromium/home-keyboard.png": "90fbc850a1459c3037053493254f77eb2217ea286fbb4a7d461f6d57e2cf7e81",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/1440-light-sending.png": "7f0f3e2c9261f9584bc7ead1f9d6c8fa5610ae5fd9e1e74c4c83b278e29ab8dd",
      "/root/.cache/kdev-control/runs/blank-home/check4/chromium/settings-workspace-apps-ho-1b1f5-h-the-same-chat-and-message-chromium/home-retry.png": "cb0c69bf32d4682ca4194e01b4dd0e9687484aa1228df88a5372863d6dd514b1",
      "/root/.cache/kdev-control/runs/blank-home/check4/chromium/settings-workspace-apps-ho-1b1f5-h-the-same-chat-and-message-chromium/home-session.png": "d89cbec25a884cfe53ccd970a1b78c3cf7ec64a4359f4427736f9e145cea8c91",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/390-light-ready.png": "386a4f6ffbcb69ca30e991c7c94315107c33b86a195fa302392ec575c899abed",
      "/root/.cache/kdev-control/runs/blank-home/check4/mobile-chrome/settings-mobile-workspace--89b99-h-the-same-chat-and-message-mobile-chrome/home-keyboard.png": "e21ba979414534341d010be2c058b9c436067a86d9e83b2051803f82d6709eab",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/390-light-sending.png": "071e038d0e25fb0868aa0c959ed305729e6a810f36b3bcb514ace104044fac85",
      "/root/.cache/kdev-control/runs/blank-home/check4/mobile-chrome/settings-mobile-workspace--89b99-h-the-same-chat-and-message-mobile-chrome/home-retry.png": "79d045be76732ffbae7abfc61ec90b0eeb3b79a94a89bfb38506cf14ae1ea8a7",
      "/root/.cache/kdev-control/runs/blank-home/check4/mobile-chrome/settings-mobile-workspace--89b99-h-the-same-chat-and-message-mobile-chrome/home-session.png": "66ce3af7186ef51c2d5c8ce3b35bcdedf5377940b2e55a2487867e0e7204e3ec",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/1440-light-recent.png": "ad8fe81ffcac70defda39b06671ae1a31cbbed018f780ddb5c9d0e4fa1c0cef4",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/390-light-recent.png": "1b9d331888ad6b539f07b9f1e9c404a634d6872613bd753380ed278ac72705e4",
      "/root/.cache/kdev-control/runs/blank-home/mobile-before.log": "f16a6e34360dde87752054f822d55c062d177858c739f33ed823387a6bf524c4",
      "/root/.cache/kdev-control/runs/blank-home/alignment-before/390-dark-centres.json": "38a8bc1671f104cab82d7982d2606edbf3b4abca40c08a38c4c80c83ec8a1f7e",
      "/root/.cache/kdev-control/runs/blank-home/alignment-before/390-light-centres.json": "38a8bc1671f104cab82d7982d2606edbf3b4abca40c08a38c4c80c83ec8a1f7e",
      "/root/.cache/kdev-control/runs/blank-home/mobile-after.log": "695721b3693ff62e10d992f1e1efb536117210f04753fb84824135e09a29c972",
      "/root/.cache/kdev-control/runs/blank-home/picker-green.log": "0679141be9bbfb617e10f438f8919b170e932dba3818ba472a7423c3dafdcfe9",
      "/root/.cache/kdev-control/runs/blank-home/alignment-after/390-dark-centres.json": "857aa527577ebee0246308099121c65833030f4c8a0c18656336f828eb6f2cbf",
      "/root/.cache/kdev-control/runs/blank-home/alignment-after/390-light-centres.json": "857aa527577ebee0246308099121c65833030f4c8a0c18656336f828eb6f2cbf",
      "/root/.cache/kdev-control/runs/blank-home/aligned-true.json": "714b6029e957733b2cd774f91e9a7ff561ce5af81bca6d74d84bbc4ba55d064b",
      "/root/.cache/kdev-control/runs/blank-home/aligned-false.json": "313a68ca3d28a679c7654cffa350d847023da153774ef6d0383327438db4ce01",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/1440-light-choose.png": "91c2cad43223ba19053d92acf46df5119d182d36aa0b90260d06acb1f8e37b33",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/1440-light-long-label.png": "09aa0c70061ada335ae34bb71c380e65f6128008fae3903b0058bd090e2d5a91",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/1440-light-typed.png": "7e1bcbdf417e364bc2aa1d11c6b935c46674156d34756aba3546b1060b58db0e",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/1440-light-failed.png": "e6fbdd0231b6b51d0cf1e1f52eb17dd6adba1424519f297d97138928dc72585d",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/1440-dark-choose.png": "a35cdf96585af5013788a167d10b793f0f8f474c83fbac664f35cadc66b96d11",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/1440-dark-long-label.png": "4c6bd767b0b81f1e09e75e582fb1c394dd0a1fa0cf3b15f06cc68557f5cfb703",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/1440-dark-typed.png": "cb7e5fcd88fab40cad1b6d7928aebc15a815ffe91bf267f3b194e03d3bfe1b61",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/1440-dark-failed.png": "4e7b0873aacc6d462f13a973d96977b7de281d04a901c6bf1e4d45f31bffe011",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/390-light-choose.png": "14e64738aa5ba833c1252ac4799ac64ad6ad91664d780ee2cf13c4e16d6f0484",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/390-light-long-label.png": "fd22765700bd168559859650cb342b9bb085864eb6c86cdd477e120ea0c7426c",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/390-light-typed.png": "916783ca3016ecb74ae82de24a6e4813d4c54820e64baec63dc6cc6a4fbcb9a7",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/390-light-failed.png": "d49e7b241690bea8451d2b4c1ae468d46cb218d075b542102b1152efe8e49e01",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/390-dark-choose.png": "deafde285e4eeafa4baeed029f803ff8a4fcbb663e88e382829b9892bbf6ef16",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/390-dark-long-label.png": "ad5bbe9a16fdd41a6f6373f591d3b3f68aa1e9ddf37756936d2ed1966091c318",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/390-dark-typed.png": "6e6f86b2f0e99ca99af1ae4714b4580f8274e5d67b3c273b4b9ddf2f407cc950",
      "/root/.cache/kdev-control/runs/blank-home/candidate-captures/390-dark-failed.png": "2d8974a382a7d6476f8504b80b8967c67b045cf0c5c3f98b5862f785916dc223"
    },
    "review": {
      "desktop/composer": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/candidate-captures/1440-light-ready.png",
        "simplicity": "One input starts the chat directly.",
        "visual": "The heading aligns with the centre of the unified composer.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "desktop/keyboard": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/check4/chromium/settings-workspace-apps-ho-1b1f5-h-the-same-chat-and-message-chromium/home-keyboard.png",
        "simplicity": "The input is reachable without opening a dialog.",
        "visual": "Desktop focus is visible. The phone input clears the simulated keyboard.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "desktop/pending": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/candidate-captures/1440-light-sending.png",
        "simplicity": "The pending state blocks further submissions.",
        "visual": "Dimmed controls retain their positions inside the border.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "desktop/retry": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/check4/chromium/settings-workspace-apps-ho-1b1f5-h-the-same-chat-and-message-chromium/home-retry.png",
        "simplicity": "The retained draft can be retried in place.",
        "visual": "Recovery controls and message remain legible together.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "desktop/session": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/check4/chromium/settings-workspace-apps-ho-1b1f5-h-the-same-chat-and-message-chromium/home-session.png",
        "simplicity": "The accepted message opens directly in Quick Chat.",
        "visual": "The opening message is visible in the conversation.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "phone/composer": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/candidate-captures/390-light-ready.png",
        "simplicity": "One input starts the chat directly.",
        "visual": "The heading aligns with the centre of the unified composer.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "phone/keyboard": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/check4/mobile-chrome/settings-mobile-workspace--89b99-h-the-same-chat-and-message-mobile-chrome/home-keyboard.png",
        "simplicity": "The input is reachable without opening a dialog.",
        "visual": "Desktop focus is visible. The phone input clears the simulated keyboard.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "phone/pending": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/candidate-captures/390-light-sending.png",
        "simplicity": "The pending state blocks further submissions.",
        "visual": "Dimmed controls retain their positions inside the border.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "phone/retry": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/check4/mobile-chrome/settings-mobile-workspace--89b99-h-the-same-chat-and-message-mobile-chrome/home-retry.png",
        "simplicity": "The retained draft can be retried in place.",
        "visual": "Recovery controls and message remain legible together.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "phone/session": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/check4/mobile-chrome/settings-mobile-workspace--89b99-h-the-same-chat-and-message-mobile-chrome/home-session.png",
        "simplicity": "The accepted message opens directly in Quick Chat.",
        "visual": "The opening message is visible in the conversation.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "desktop/recent": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/candidate-captures/1440-light-recent.png",
        "simplicity": "Three rows reopen sessions without an extra menu.",
        "visual": "The long title truncates before the time column.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "phone/recent": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/candidate-captures/390-light-recent.png",
        "simplicity": "Three rows reopen sessions without an extra menu.",
        "visual": "The long title truncates before the time column.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      }
    }
  },
  {
    "id": "connect",
    "attempt": 1,
    "revision": "a530fd82de9e5d43a5b94c493395d20cb115991d",
    "digest": "8b2faaa85556d3e414bce21732ba05056a717687ea930dcdedae17615a5fca16",
    "verdict": "pass",
    "observed": "Agent loading, retry, restricted access, setup and return passed on desktop and phone. A viewer with no remaining workspace saw the creation route.",
    "evidence": [
      "/root/.cache/kdev-control/runs/blank-home/unit4.log",
      "/root/.cache/kdev-control/runs/blank-home/home-final.log",
      "/root/.cache/kdev-control/runs/blank-home/check4/chromium.log",
      "/root/.cache/kdev-control/runs/blank-home/check4/mobile-chrome.log",
      "/root/.cache/kdev-control/runs/blank-home/check4/auth.log",
      "/root/.cache/kdev-control/runs/blank-home/check4/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/no-workspace-desktop.png",
      "/root/.cache/kdev-control/runs/blank-home/check4/chromium/settings-workspace-apps-ho-18379-e-and-refreshes-after-setup-chromium/home-loading.png",
      "/root/.cache/kdev-control/runs/blank-home/check4/chromium/settings-workspace-apps-ho-18379-e-and-refreshes-after-setup-chromium/home-error.png",
      "/root/.cache/kdev-control/runs/blank-home/check4/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-restricted-desktop.png",
      "/root/.cache/kdev-control/runs/blank-home/check4/chromium/settings-workspace-apps-ho-18379-e-and-refreshes-after-setup-chromium/home-connect.png",
      "/root/.cache/kdev-control/runs/blank-home/check4/chromium/settings-workspace-apps-ho-18379-e-and-refreshes-after-setup-chromium/home-ready.png",
      "/root/.cache/kdev-control/runs/blank-home/check4/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/no-workspace-phone.png",
      "/root/.cache/kdev-control/runs/blank-home/check4/mobile-chrome/settings-mobile-workspace--78d9b-e-and-refreshes-after-setup-mobile-chrome/home-loading.png",
      "/root/.cache/kdev-control/runs/blank-home/check4/mobile-chrome/settings-mobile-workspace--78d9b-e-and-refreshes-after-setup-mobile-chrome/home-error.png",
      "/root/.cache/kdev-control/runs/blank-home/check4/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-restricted-phone.png",
      "/root/.cache/kdev-control/runs/blank-home/check4/mobile-chrome/settings-mobile-workspace--78d9b-e-and-refreshes-after-setup-mobile-chrome/home-connect.png",
      "/root/.cache/kdev-control/runs/blank-home/check4/mobile-chrome/settings-mobile-workspace--78d9b-e-and-refreshes-after-setup-mobile-chrome/home-ready.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/blank-home/unit4.log": "0fd30245bfdd446e40d378603fd2cbac2ba695bd614ea98bbe5c21d43e9197ee",
      "/root/.cache/kdev-control/runs/blank-home/home-final.log": "b18e7a6d8d70e47498078740746aae0bf8139fac6bd4b9b04eed2786e3715863",
      "/root/.cache/kdev-control/runs/blank-home/check4/chromium.log": "84db6643095fc5adf630ff8bcbd8476a7939601f2f500234aee30c7386ca4f4a",
      "/root/.cache/kdev-control/runs/blank-home/check4/mobile-chrome.log": "828e28e08237ea69dd8d5944e00a3160c6e8fc8b49c19f5ae9d16ce744874bbc",
      "/root/.cache/kdev-control/runs/blank-home/check4/auth.log": "311f2b9686c67e4bdae074a579bf7b719662899d05d28fb40d30cf9559c8ce75",
      "/root/.cache/kdev-control/runs/blank-home/check4/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/no-workspace-desktop.png": "c1729812936a1c904c91e0293354d0e2505c2d3d26c9d60838f069e158aeb4dd",
      "/root/.cache/kdev-control/runs/blank-home/check4/chromium/settings-workspace-apps-ho-18379-e-and-refreshes-after-setup-chromium/home-loading.png": "962b39fc33c4d5cb3e1702cbada3351f6f7b682216477b3b05dd3c1572d6396e",
      "/root/.cache/kdev-control/runs/blank-home/check4/chromium/settings-workspace-apps-ho-18379-e-and-refreshes-after-setup-chromium/home-error.png": "eec74ab72e731354faf146bb4fbf2aefb212ca5a4096e25bd1b03c1ee4ce08f6",
      "/root/.cache/kdev-control/runs/blank-home/check4/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-restricted-desktop.png": "d6726ca8fcc8af851649001427d58490b0185bcbe106e690a21cfd4b6ff69130",
      "/root/.cache/kdev-control/runs/blank-home/check4/chromium/settings-workspace-apps-ho-18379-e-and-refreshes-after-setup-chromium/home-connect.png": "1baa0901456117c0fbfb2c07d7c0bd187980c449b9587ea5338a3404f18da5e1",
      "/root/.cache/kdev-control/runs/blank-home/check4/chromium/settings-workspace-apps-ho-18379-e-and-refreshes-after-setup-chromium/home-ready.png": "90fbc850a1459c3037053493254f77eb2217ea286fbb4a7d461f6d57e2cf7e81",
      "/root/.cache/kdev-control/runs/blank-home/check4/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/no-workspace-phone.png": "8e203a576a9ee2c08f74fdf44653141dfb5d6cdcab04b080c531795f8dbb038f",
      "/root/.cache/kdev-control/runs/blank-home/check4/mobile-chrome/settings-mobile-workspace--78d9b-e-and-refreshes-after-setup-mobile-chrome/home-loading.png": "2cd3006afa6f2266a125533914352b4679c7fc8f7bae2982fcc964694d930bb9",
      "/root/.cache/kdev-control/runs/blank-home/check4/mobile-chrome/settings-mobile-workspace--78d9b-e-and-refreshes-after-setup-mobile-chrome/home-error.png": "40ccfe8ff782adca5e4daece9173ce1260b7b6235b0a0dea5dbee1371db65352",
      "/root/.cache/kdev-control/runs/blank-home/check4/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-restricted-phone.png": "f152f07e7ede7fc831b3c0b6e2f4af5ffee0b95f99c815939c524ffbeb33b972",
      "/root/.cache/kdev-control/runs/blank-home/check4/mobile-chrome/settings-mobile-workspace--78d9b-e-and-refreshes-after-setup-mobile-chrome/home-connect.png": "970511e795253e99ecabfc48589dca6b7ff9ee3fea937e33991bd44f8dcdac7d",
      "/root/.cache/kdev-control/runs/blank-home/check4/mobile-chrome/settings-mobile-workspace--78d9b-e-and-refreshes-after-setup-mobile-chrome/home-ready.png": "7bc2cebb39377e9c83ae939fd9e6b2765ad735af202f6bcd47be3702c5fd3c0f"
    },
    "review": {
      "desktop/no-workspace": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/check4/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/no-workspace-desktop.png",
        "simplicity": "One action opens workspace creation.",
        "visual": "The creation prompt is centred in the available area.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "desktop/loading": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/check4/chromium/settings-workspace-apps-ho-18379-e-and-refreshes-after-setup-chromium/home-loading.png",
        "simplicity": "One placeholder reserves the input area.",
        "visual": "The skeleton follows the size and position of the input.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "desktop/error": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/check4/chromium/settings-workspace-apps-ho-18379-e-and-refreshes-after-setup-chromium/home-error.png",
        "simplicity": "A single action retries the agent read.",
        "visual": "The outline action is visible below the heading.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "desktop/restricted": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/check4/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-restricted-desktop.png",
        "simplicity": "A short explanation replaces the unavailable setup action.",
        "visual": "The guidance wraps within the content column.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "desktop/connect": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/check4/chromium/settings-workspace-apps-ho-18379-e-and-refreshes-after-setup-chromium/home-connect.png",
        "simplicity": "The primary action goes directly to agent setup.",
        "visual": "The muted description separates heading and action.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "desktop/ready": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/check4/chromium/settings-workspace-apps-ho-18379-e-and-refreshes-after-setup-chromium/home-ready.png",
        "simplicity": "Returning from agent setup reveals the composer.",
        "visual": "The heading and input fit within the available width.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "phone/no-workspace": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/check4/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/no-workspace-phone.png",
        "simplicity": "One action opens workspace creation.",
        "visual": "The creation prompt is centred in the available area.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "phone/loading": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/check4/mobile-chrome/settings-mobile-workspace--78d9b-e-and-refreshes-after-setup-mobile-chrome/home-loading.png",
        "simplicity": "One placeholder reserves the input area.",
        "visual": "The skeleton follows the size and position of the input.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "phone/error": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/check4/mobile-chrome/settings-mobile-workspace--78d9b-e-and-refreshes-after-setup-mobile-chrome/home-error.png",
        "simplicity": "A single action retries the agent read.",
        "visual": "The outline action is visible below the heading.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "phone/restricted": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/check4/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-restricted-phone.png",
        "simplicity": "A short explanation replaces the unavailable setup action.",
        "visual": "The guidance wraps within the content column.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "phone/connect": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/check4/mobile-chrome/settings-mobile-workspace--78d9b-e-and-refreshes-after-setup-mobile-chrome/home-connect.png",
        "simplicity": "The primary action goes directly to agent setup.",
        "visual": "The muted description separates heading and action.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      },
      "phone/ready": {
        "capture": "/root/.cache/kdev-control/runs/blank-home/check4/mobile-chrome/settings-mobile-workspace--78d9b-e-and-refreshes-after-setup-mobile-chrome/home-ready.png",
        "simplicity": "Returning from agent setup reveals the composer.",
        "visual": "The heading and input fit within the available width.",
        "visual_verdict": "pass",
        "simplicity_verdict": "pass"
      }
    }
  },
  {
    "id": "send",
    "attempt": 2,
    "revision": "a51da9305e2a",
    "digest": "84f93bf8dae27a8ac0ed687fe55f7ecc050f3a8bf48335b74766614dcc3ad251",
    "verdict": "fail",
    "observed": "After returning to Home before the upload finished, the desktop form did not show the completed file.",
    "resolution": "Forward completed uploads to the reopened form for the same workspace and user.",
    "evidence": [
      "/root/.cache/kdev-control/runs/blank-home/follow/chromium.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/blank-home/follow/chromium.log": "6c0aa330318312a4a3abd532cd2a622bd9906231ee900c66287afaccf4ab4ca9"
    }
  }
]
```
