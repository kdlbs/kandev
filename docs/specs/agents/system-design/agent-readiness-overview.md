---
status: draft
system: agents
created: 2026-12-30
requirements:
  - REQ-AGENTS-READINESS-OVERVIEW-001
  - REQ-AGENTS-READINESS-OVERVIEW-002
  - REQ-AGENTS-READINESS-OVERVIEW-003
  - REQ-AGENTS-READINESS-OVERVIEW-004
---

# Agent readiness overview system design

## Boundary

This is a web presentation change. It reads `host_setup` and
`model_config.status` from the existing `AvailableAgent` projection. It adds no
API, stored field or probe. [Agent setup readiness](agent-setup-readiness.md)
owns evidence, checks, authority and late-result fencing.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| REQ-AGENTS-READINESS-OVERVIEW-001 | [Classification](#classification), [Sign-in action](#sign-in-action), [Stable rows](#stable-rows) |
| REQ-AGENTS-READINESS-OVERVIEW-002 | [Agents settings](#agents-settings) |
| REQ-AGENTS-READINESS-OVERVIEW-003 | [First run](#first-run) |
| REQ-AGENTS-READINESS-OVERVIEW-004 | [Start Task](#start-task) |

## Classification

Add a pure `agentReadiness` function in `apps/web/lib/agent-readiness.ts`. It
takes availability, `host_setup`, capability status and the optional
`AgentSetupCheck`. It returns a group and a reason. Settings and first run both
use it. Evaluate the first matching row:

| Evidence | Group | Reason |
| --- | --- | --- |
| Not available | other | not installed |
| Claude or Codex, `sign_in_required` | sign-in | none |
| Claude or Codex, `ready` | ready | none |
| Claude or Codex, otherwise | other | unable to verify, with the existing scope hint |
| `auth_required` | sign-in | none |
| `failed` or `unsupported` | other | existing localized error |
| `probing` | other | checking |
| `ok`, `not_configured` or no status | ready | none |

Use `isHostSetupAgent` to select the Claude and Codex rows. A completed explicit
check replaces the broadcast `host_setup` as it does today. A check in progress
or failed check does not change the group. It adds `checking` or `check_failed`
to the result. The hook retains the last settled group while a generic
agent reports `probing` again, so a rescan does not move rows back and forth.

## Sign-in action

Extract `AgentSignInAction` from the current `AgentHostSetupActions` and
`AuthDialogs` in `installed-agent-card.tsx`. It renders one **Sign in** button,
the administrator hint, or **Check again** after a failed check. It selects the
existing surface by agent:

- `CodexLoginDialog` for a Codex runtime revision, with its terminal fallback.
- `AntigravityLoginDialog` for the standalone Antigravity runtime.
- `AgentLoginDialog` when a login command exists.
- `HostShellDialog` when no login command exists, as for Pi.

Claude and Codex call the existing `checkSignIn`. Other agents keep their
existing discovery refresh on completion. The button's accessible name includes
the agent. Provider error detail remains sanitized and appears as the button's
tooltip and description. The dialogs already identify the Kandev server for
Codex. `AgentLoginDialog` and `HostShellDialog` receive the same sentence.

The install catalog keeps `AgentHostSetupActions` for its install-to-sign-in
handoff. That component composes the shared action and drops the server
location from its label.

## Stable rows

Dialogs belong to their row. Moving a row to another React parent would unmount
an open sign-in dialog when a broadcast changes the group. Render group headings
and agent rows as siblings in one keyed list, with each row keyed by agent name.
Reordering then preserves row state. First and last row classes supply the group
border without wrapper elements. Each heading is a real heading, and each row
is labelled by its agent name.

One polite live region per surface announces a settled move to Ready. If the
dialog opener is gone, focus goes to the row's expand control. Start Task keeps
its existing fallback to the agent selector.

## Agents settings

`page.tsx` classifies the output of `agentCards`, preserving
`orderAgentsForDisplay` inside each group. `DynamicAgentsCard` stays above the
groups because it is virtual and has no sign-in state.

`InstalledAgentCard` owns the row. `AgentRowActions` renders its buttons and
anchors the `AgentRuntimeInfo` popover or drawer to the Runtime details button.
The update button calls the existing `onOpenRuntime` with itself as opener. Do
not mount another manager. The [runtime manager](runtime-update-manager.md) uses
the page menu button as its focus fallback.

`useCollapsedAgentBlocks.collapsed` accepts a default. Only an absent entry uses
that default. Stored `true` and `false`, storage errors and session overrides
keep their behavior. The storage key and format do not change.

`AgentProfilesSubList` uses divided rows without inner cards. The summary line
uses the existing fallback classifier and labels. `ProfileRowActions` shows
Duplicate and Delete as buttons at every width. `ProfileRow` is also used by the
agent page, which receives the same row treatment.

An `AgentsPageMenu` component replaces `InstalledAgentsHeader` and
`RuntimeUpdatesButton`. It uses the update count from
`buildRuntimeUpdateManagerModel`. `AgentOptionsDialog` accepts controlled open
state. Opening a dialog, drawer or shell waits for the menu to close, so the two
focus scopes do not compete.

On a narrow row, sign-in and the row buttons move to a second line when there is
more than the Runtime details button. The profile count hides through a container
query while a check runs. Buttons use 44px touch targets. The settings page
remains the only scroll owner.

## First run

`StepAgents` uses the same classification and keyed list. A Ready row keeps
`CollapsibleTrigger` and shows the model name as a quiet label. This preserves
lazy discovery and the hidden mounted content defined by
[first-run setup](first-run-agent-setup.md). A profile-specific failure still
appears inside that expanded row, with its link to profile settings. It does not
move an agent whose agent-wide result is Ready.

Rows needing sign-in render no trigger. `NotInstalledItems` moves into a
collapsible section that opens when there are no installed agents or when an
initiated install is active. The phone tour exclusion does not change.

## Start Task

Move `TaskHostSetupAction` from `AgentColumn` to the dialog footer slot. Build
its input in `task-create-dialog-prop-builders.ts` from the values that
`buildDialogFormBodyProps` already supplies. Keep `matchesTaskHostSetupContext`
as the eligibility rule and keep the profile and executor key that discards late
results.

The slot uses the existing supporting-notice position. It hides `executorHint`
while visible and keeps `executorSourceNotice`. Desktop places the notice at the
left of the footer. Every phone layout pins it above the buttons, so the footer
owns the only instance and a viewport change, such as an opening keyboard, does
not unmount an open sign-in surface. When `compactPhone` is true, the executor
notices stay in `TaskCreateDialogShortViewportContent` in the form.

Pass the agent trigger ID from the form to the action as its focus fallback.
The footer never reads the setup result to compute `startBlockedReason`.

Claude and Codex read their host check. Other agents read the `auth_required`
capability status and probe again after their sign-in surface closes. For them,
any credential-shaped environment variable on the profile or executor makes the
context ineligible. `useTaskSignInCoverage` also removes the lock from the
closed selector for a covered profile.

## Failure behavior

- A failed check keeps the row in place with **Check again**.
- A closed or cancelled sign-in leaves the group and **Sign in** unchanged.
- A failed collapse write keeps the existing session override.
- An unknown status never enters Ready for Claude or Codex.

## Related contracts

- [Requirements](../requirements/agent-readiness-overview.md)
- [Native Codex sign-in](codex-chatgpt-login.md)
- [Runtime identity display](runtime-identity-display.md)
- [Implementation package](../../../plans/simplify-agent-sign-in/plan.md)
