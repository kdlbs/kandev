---
status: active
system: agents
created: 2026-09-29
updated: 2027-01-01
owners:
  - kandev
---

# Profile capability discovery requirements

## Overview

An agent profile can select a different runtime through its environment, CLI flags, or command prefix.
Its model picker must describe that runtime when the user refreshes discovery.
Agents owns this contract because it owns profiles and provider capabilities.

This capability extends the launch context of discovery.
[Dynamic provider options](dynamic-provider-options.md) continues to own model-dependent option interpretation and reconciliation.
[Runtime updates](runtime-updates.md) continues to own managed package selection and activation.

## Terms

- **Launch settings:** Profile environment entries, CLI flags, and command prefix, combined with the effective managed runtime selection.
- **Draft:** The current editor values, including changes that the user has not saved.
- **Host discovery:** A temporary provider process on the Kandev host. It does not predict remote executor capabilities.

## Requirements

### REQ-AGENTS-PROFILE-DISCOVERY-001: Profile launch settings in discovery

**Intent:** A profile advertises choices from the same launch settings that its host session uses.

#### Acceptance criteria

- **AC-AGENTS-PROFILE-DISCOVERY-001.1:** When an editor opens a saved concrete profile, discovery shall use its saved launch settings and effective managed runtime.
- **AC-AGENTS-PROFILE-DISCOVERY-001.2:** When the user refreshes an edited or new concrete profile, discovery shall use the complete current draft without saving it.
- **AC-AGENTS-PROFILE-DISCOVERY-001.3:** Both model-list discovery and model-option resolution shall apply the same validated environment entries, ordered CLI arguments, and command prefix.
- **AC-AGENTS-PROFILE-DISCOVERY-001.4:** Discovery shall enforce the existing authority for profile execution settings and secret references. Invalid or inaccessible inputs shall fail before provider startup.
- **AC-AGENTS-PROFILE-DISCOVERY-001.5:** Discovery shall not create a Kandev task session, send a model prompt, save a profile, or alter a live session.
- **AC-AGENTS-PROFILE-DISCOVERY-001.6:** Agent-wide discovery shall retain its default launch context. Profile observations shall not replace agent-wide results or another profile's results.

### REQ-AGENTS-PROFILE-DISCOVERY-002: Correct results across context changes

**Intent:** Discovery results remain attributable to the launch settings that produced them.

#### Acceptance criteria

- **AC-AGENTS-PROFILE-DISCOVERY-002.1:** Profiles with different launch settings shall not share capability results. Identical authorized contexts can reuse bounded discovery work.
- **AC-AGENTS-PROFILE-DISCOVERY-002.2:** Refresh shall read current secret bindings and the effective runtime selection. It shall not reuse results from an older value or runtime generation.
- **AC-AGENTS-PROFILE-DISCOVERY-002.3:** When the user changes launch settings during discovery, an older response shall not replace the current context's results.
- **AC-AGENTS-PROFILE-DISCOVERY-002.4:** Invalid settings, missing runtimes, unsupported discovery, and provider failures shall remain visible. Kandev shall not silently retry with default launch settings.
- **AC-AGENTS-PROFILE-DISCOVERY-002.5:** Responses, shared caches, diagnostic logs, and metrics shall not disclose secret values or raw launch settings containing credentials.

### REQ-AGENTS-PROFILE-DISCOVERY-003: Profile editor refresh behavior

**Intent:** Users can refresh a profile without losing their saved selection or unfinished edits.

#### Acceptance criteria

- **AC-AGENTS-PROFILE-DISCOVERY-003.1:** A launch-setting edit shall mark discovery stale and expose Refresh. Typing shall not start provider processes with each partial edit.
- **AC-AGENTS-PROFILE-DISCOVERY-003.2:** Refresh shall show progress and then either matching choices or a retryable error. Stale choices shall not appear authoritative. When discovery reports that provider authentication is required or the provider is not installed, the profile editor shall retain its existing login and host-terminal recovery actions alongside refresh.
- **AC-AGENTS-PROFILE-DISCOVERY-003.3:** Refresh, failure, and a missing selected model shall preserve draft and saved selections. Existing save and model-option reconciliation rules shall remain effective.
- **AC-AGENTS-PROFILE-DISCOVERY-003.4:** Desktop and phone editors shall offer the same refresh, selection, and retry outcomes through localized, keyboard-accessible and touch-accessible controls.
- **AC-AGENTS-PROFILE-DISCOVERY-003.5:** The profile editor's model-list refresh
  shall use a compact icon action aligned with its selectors, with a localized
  accessible name and busy feedback. At the standard font size it shall measure
  28px square on fine-pointer desktop and at least 44px square on phone or
  coarse-pointer surfaces, following the shared
  [control-sizing contract](../../ui/requirements/control-sizing.md). Error,
  retry, and authentication recovery shall remain available without enlarging
  the desktop refresh action.
- **AC-AGENTS-PROFILE-DISCOVERY-003.6:** During initial discovery and refresh,
  each affected profile field shall show localized checking text and a spinner
  in place of the dropdown arrow, without dimming the selected value. Only
  fields without a known selection shall show a skeleton. Unverified choices
  shall remain unavailable. Model-only resolution shall not mark mode busy.
- **AC-AGENTS-PROFILE-DISCOVERY-003.7:** On success the editor shall restore
  the dropdown controls without a visible success message. Model information
  and the selected mode's description shall appear under their respective
  fields when supplied. A failed check shall identify affected fields in
  amber and offer visible, localized recovery without discarding edits.
  A stale draft shall not appear to be checking until refresh starts.
- **AC-AGENTS-PROFILE-DISCOVERY-003.8:** In the profile editor, the adjacent
  auto-approval switch shall retain its trusted-workspace warning in a neutral
  settings row with an amber triangle. A visible localized high-risk label
  shall accompany an enabled switch. Discovery shall not change this setting.

### REQ-AGENTS-PROFILE-DISCOVERY-004: Model-option cache reuse and inline loading feedback

**Intent:** Changing model configuration options does not trigger redundant provider probes, and option-resolution progress stays visually attached to the model selector without shifting surrounding form layout.

#### Acceptance criteria

- **AC-AGENTS-PROFILE-DISCOVERY-004.1:** Selecting or changing a resolved provider configuration option value, or reconciling unsupported saved options after a model change, shall not start a new model-option probe or clear the resolved option list while the selected model, mode, and profile launch context are unchanged.
- **AC-AGENTS-PROFILE-DISCOVERY-004.2:** Returning to a previously resolved model and mode within the same profile launch context and discovery revision shall reuse the cached option snapshot without showing a loading state or issuing a duplicate probe, until explicit refresh, launch-setting edit, or runtime activation invalidates the context.
- **AC-AGENTS-PROFILE-DISCOVERY-004.3:** Successful baseline profile discovery for an unchanged default model and mode shall make that context's model options available for cache reuse without requiring a second provider probe on initial load, and candidate model preview during composed selection shall reuse the active profile cache without invalidating the profile's discovery revision.
- **AC-AGENTS-PROFILE-DISCOVERY-004.4:** While model-dependent options are resolving on settings surfaces, the model selector trigger shall display an inline loading state directly on the control (an accented border, busy accessibility state, and a localized loading indicator with spinner) instead of rendering a separate loading paragraph below the selector that shifts surrounding layout. Actionable error and retry controls shall remain below the selector.
- **AC-AGENTS-PROFILE-DISCOVERY-004.5:** Desktop and phone settings surfaces shall keep the current model label visible during loading, retain the 28px fine-pointer desktop and at least 44px phone/coarse-pointer control height contract without horizontal document overflow, and preserve non-color, reduced-motion, and screen-reader status legibility.

### REQ-AGENTS-PROFILE-DISCOVERY-005: Saved login precedence warning

**Intent:** OpenCode prefers a saved login over `OPENCODE_API_KEY`. A user who adds a key for a second account must learn that the first account can still be used.

#### Acceptance criteria

- **AC-AGENTS-PROFILE-DISCOVERY-005.1:** When discovery succeeds for an OpenCode profile whose launch settings provide a non-empty `OPENCODE_API_KEY`, and the credential store selected by the same settings has an active OpenCode or OpenCode Go login, the profile editor shall warn that OpenCode can use the saved login instead of the key. The warning shall name the variable and state how to separate the accounts.
- **AC-AGENTS-PROFILE-DISCOVERY-005.2:** The editor shall not show the warning when the profile does not provide the key, when the selected store has no such active login, or when the store cannot be checked. A failed, timed-out, or unsupported check shall not change discovery status, models, or saving.
- **AC-AGENTS-PROFILE-DISCOVERY-005.3:** The check shall not change or refresh a login. Responses, caches, logs, and metrics shall not contain credential values, account labels, or account identifiers.
- **AC-AGENTS-PROFILE-DISCOVERY-005.4:** A launch-setting edit shall remove the warning until discovery runs for the new settings. Refresh shall check the store again.
- **AC-AGENTS-PROFILE-DISCOVERY-005.5:** Desktop and phone editors shall show the same localized warning without relying on color, without blocking Save, and without horizontal page overflow.

## Out of scope

- Detecting saved-login precedence for other agents, remote executors, OpenCode v1, or profiles with a command prefix.

- Updating the Codex CLI bundled inside an ACP bridge or changing runtime updater labels.
- Selecting a runtime binary automatically or performing arbitrary package installation during profile refresh. [Managed runtime recovery](managed-npm-runtime-recovery.md) owns verified missing Codex dependencies (005). [Incomplete cache recovery](managed-npm-cache-recovery.md) owns missing execution metadata (006). These exceptions do not authorize general updater behavior.
- Remote executor probes, workspace environment overlays, repository setup scripts, and executor authentication parity.
- Changing live session model selection, exact-model policy, provider gateway authentication, or dynamic-profile routing.
- Changing agent-wide or workflow-only discovery when no concrete profile context is available.

Host discovery remains an editing aid. Executor startup retains its existing model-selection authority.

## Implementation plans

- [Profile capability discovery](../../../plans/profile-capability-discovery/plan.md)
- [First-run agent setup and compact profile refresh](../../../plans/first-run-agent-setup/plan.md)
- [Generic launch wrapper implementation plan](../../../plans/generic-launch-wrappers/plan.md)
- [First-draft profile discovery repair](../../../plans/first-draft-profile-discovery/plan.md)
- [Profile model options caching and inline loading UX](../../../plans/profile-model-options-cache-and-ux/plan.md)
- [Inline profile checks](../../../plans/profile-inline-checks/plan.md)
- [OpenCode account separation](../../../plans/opencode-account-separation/plan.md)
