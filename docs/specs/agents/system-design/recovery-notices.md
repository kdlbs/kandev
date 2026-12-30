---
status: draft
system: agents
created: 2026-12-30
requirements:
  - REQ-AGENTS-RECOVERY-NOTICE-001
  - REQ-AGENTS-RECOVERY-NOTICE-002
  - REQ-AGENTS-RECOVERY-NOTICE-003
owners:
  - Kandev
---

# Recovery Notices System Design

## Purpose and boundaries

This is a frontend presentation change. It adds no backend call, stored field or
recovery operation. [Session recovery failures](session-recovery-failures.md)
keeps model selection, correlation, pending admission and diagnostics.
The [ADR](../../../decisions/2026-09-20-active-session-recovery-owner.md) keeps
one owner in the composer region; its amendment allows the overflow menu.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-AGENTS-RECOVERY-NOTICE-001` | [Shared notice](#shared-notice), [Attempts](#attempts) |
| `REQ-AGENTS-RECOVERY-NOTICE-002` | [Action placement](#action-placement), [Copy](#copy), [Dynamic routes](#dynamic-routes) |
| `REQ-AGENTS-RECOVERY-NOTICE-003` | [Dependent panels](#dependent-panels) |

## Shared notice

`RecoveryNotice` is a layout component beside `SessionRecoveryCard`. It is
extracted from `ProviderQuotaRecoveryBar`, which becomes its first consumer.
Its inputs are an icon kind, title, reason, optional body, at most two visible
actions, menu actions, busy state and detail content. It owns the menu, the
details toggle, wrapping, target sizes and the polite status region. It has no
store access and does not decide eligibility.

`SessionRecoveryCard` remains the active owner. It keeps its element ID, focus
handling, 50dvh scroll limit, relocation confirmation and child dialogs. It maps
`useRecoveryPresentation` and `useRecoveryChoices` to the notice and no longer
renders a separate header and action body. Login guidance, thinking recovery,
missing-branch controls and relocation progress render in the notice body.

`RecoveryActions` stays for the stopped-session banner and the task-level launch
surfaces, which are out of scope.

## Action placement

A pure function receives the final eligible choices, the cause and whether a
handoff is possible. It returns the main action, the second action and the menu.
It never creates a recovery choice, so existing filters stay authoritative.

| Cause | Main action | Second action |
| --- | --- | --- |
| Generic stop or interruption | Resume | Use another agent |
| Pending dynamic route | Try next agent | Retry |
| Authentication | Resume or Restart session | None |
| Local storage capacity | Open storage settings | Resume |
| Other storage cause | Existing recommended choice | None |
| Managed runtime | Retry runtime | None |
| Clone relocation | Move files and resume | None |
| Any other cause | Existing recommended choice | None |

Rules apply in this order: relocation, authentication, storage, managed runtime,
pending route, then the remaining causes. For a pending route with one of the
earlier causes, the cause supplies the title and body, and the route supplies the
actions. A missing profile keeps Start fresh session as the main action. A
non-retryable refusal has no main action. Everything left over goes to the menu
in its existing order.

Action disclosures render under the reason when the action is visible. Otherwise
they render as the menu item's description. This covers history continuation,
the provider-restored Resume and a fresh start that loses the conversation.

## Copy

| State | Title | Reason |
| --- | --- | --- |
| Generic stop | The agent stopped | Existing safe summary |
| Route needs a decision | The agent couldn't continue | Route reason, else the safe failure summary |
| Route waits | Waiting for an available agent | Deadline when known, else the route reason |
| Authentication | Sign in to {{provider}} | Run the command on the named environment, then restart or resume |
| Low disk space or full filesystem | Not enough disk space | Known measurements and the existing free-space guidance |
| Managed runtime | Existing title | One short sentence; settings guidance moves to details |
| Relocation | Move your files to resume | They are safe in an older copy of the repository |
| Failed resume | Couldn't resume the session | Existing classified failure |

A full filesystem can lack inodes instead of bytes, so its details keep that
explanation. `candidate_order` explains a selection, not a failure, and is not
used as a reason. Multiple login methods use a sentence that does not say "this
command". Unknown providers use the existing generic sign-in title. Other
specific startup titles stay unchanged.

New keys go in the `chat` namespace in every locale. Remove keys that lose their
last use.

## Attempts

The notice stays mounted while an attempt runs. The operation label replaces the
reason, and actions stay in place but disabled. Technical details stays usable.
After a failed attempt the title and reason describe that attempt. The original
cause moves to details. `providerQuotaOutcome` already does this for usage limits;
generalize it instead of adding a second classifier. Authoritative matching
recovery still retires the notice.

## Dynamic routes

`DynamicRouteRecovery` and the recovery card currently render two surfaces. Both
have the session recovery context in task Chat and in the preview Plan tab.

Move the request, pending state and generation checks of `DynamicRouteRecovery`
to a hook. While a route is pending, `SessionRecoveryCard` uses that hook when a
recovery model exists. Otherwise `DynamicRouteRecovery` renders the same notice
alone. Exactly one of them mounts the route actions.

Try next agent sends the existing `skip` action, which the backend resolves like
`try_next`. `dynamicRouteOwnsRecovery` keeps filtering actions that relaunch the
session. A `retrying` route therefore still offers Resume in the menu. Route
updates move the notice between states without a reload.

This replaces the two-surface composition in
[dynamic profile route recovery](dynamic-profile-route-recovery.md#recovery-actions-while-a-route-is-pending-002).
Its eligibility rules are unchanged. The work order that ships this behavior
updates that paragraph.

## Dependent panels

`WorkspaceUnavailable` already finds a correlated, visible owner. When it finds
one and no restoration is pending, it renders the muted sentence. Files, Changes
and the terminals pass which content they hold, because the sentence differs.
Correlation, visibility checks, independent failures and Retry stay unchanged. A
terminal panel that has no attachable terminal uses the same sentence instead of
its connecting state.
The reveal link and its focus callback are removed with their last caller.
Phone keeps its existing Chat tab as the way back to the notice.

## Desktop and phone

Desktop shows icon, text and actions on one wrapping row. Phone shows the text
first, then one action row. Visible phone buttons keep the shared 32-pixel face
with a 44-pixel target. The menu uses the shared dropdown on both, like the
shipped usage-limit notice, which is the nearest phone exemplar. The transcript
stays a sibling scroll region.

## Failure and recovery

Missing or unknown data uses the generic row of the copy table. A route action
that the server rejects returns to the current projection. Presentation state is
not persisted, so reload derives the same notice from the session.

## Security

Titles and reasons use only localized text and values that already pass the
existing sanitizers. Raw provider text stays in the sanitized details.

## Related decisions

- [Active session recovery ownership](../../../decisions/2026-09-20-active-session-recovery-owner.md)
