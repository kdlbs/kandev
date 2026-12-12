---
status: current
system: agents
requirements:
  - REQ-AGENTS-RUNTIME-IDENTITY-001
---

# Agent runtime identity display design

## Boundary and requirement mapping

Agents owns provider runtime identity and the settings projection. This presentation change
uses existing metadata without introducing storage, launch policy, or an independent UI contract.

| Requirement | Design sections |
| --- | --- |
| REQ-AGENTS-RUNTIME-IDENTITY-001 | Identity projection, Runtime details action, verification |

Related contracts: [runtime updates](runtime-updates-01.md),
[runtime ownership](runtime-update-notifications.md), and
[host CLI discovery](host-cli-model-discovery.md).

## Identity projection

Use `presentAgentRuntimeIdentity` for the selected runtime and
`presentHostCLIVersion` for the observed CLI. Both projections use fields
already available to `InstalledAgentCard`. Resolve translated labels during render.
Do not branch on Copilot's provider ID, PATH contents, translated strings, or the mere presence
of an npm package. Update ownership describes the selected structured runtime through
`RuntimeUpdateCapabilities`, rather than the installer of a detected authentication CLI.

Use current `runtimeUpdateStatus` when available: `owner=kandev`,
`mechanism=npm_candidate`, and `management=managed` identify managed npm; use its package
and effective version. `source=native` or native/manual ownership identifies native selection;
`update_mode=self_update` identifies harness-owned updating, not managed npm ownership.
For external/custom/unsupported entries, keep those distinct rather than fabricating managed identity.
An OpenCode native source takes priority over npm fallback metadata. Never use `managed_fallback`
on the status as a general native detector: its value can depend on validated fallback activation.

While the status is absent, a supported pinned `runtimeUpdate` with no managed fallback can
identify managed npm only where selection is unambiguous. OpenCode's selected source is not
fully expressed by that DTO, so await its status instead. Any ambiguous or unrecognized
combination returns unknown. A known runtime with no effective version shows unknown version.
Never substitute `current_version`, host `cli_version`, latest release, or an observed fallback
version for the effective managed selection. Status read failure preserves diagnostics access.

## Runtime details action

Put a ghost info button immediately before the runtime update and profile
collapse controls in `InstalledAgentCard`'s action group. Align it with the
neighboring icon buttons. Preserve header status, authentication, and setup
affordances, including the Antigravity CLI setup link when applicable.
Profile collapse controls only the profile list. The info button is available
even for a saved agent whose installed runtime identity is unknown.

Render the body only on demand. One short heading scopes the selected runtime
to new sessions. Show its source and any relevant package and effective
version. Use the ACP bridge label for a managed Codex ACP selection and keep
the exact package with the selected runtime. Show Antigravity's selected
variant with its runtime details. When `matched_path` or
`presentHostCLIVersion` provides evidence, show a Diagnostics group beneath
the runtime. Keep the existing unknown-version reasons. Render technical
values as selectable text that wraps, including paths with no whitespace.
The button owns transient view state. Opening it consumes already loaded data.

### Desktop and phone

Match the info icon and quiet treatment of `SettingsInfo`. On fine-pointer
desktop, use a click-open, non-modal `Popover` anchored to the button. The
body stays inside the available viewport space and can scroll when constrained.
Use collision padding and the shared popover's available-width and
available-height values.

Use the `SettingsInfo` drawer as the phone precedent. Branch on
`useResponsiveBreakpoint` for phone width or a non-fine pointer. The card's
actions wrap beneath the identity and the info button opens the shared bottom
`Drawer`. A fixed title names the agent, one bounded body scrolls inside the
drawer, and a Close button clears the bottom safe area. Use dynamic viewport
height for the drawer limit. Both presentations render the same details
body from the same projections.

Use 28px on fine-pointer desktop and at least 44px in both dimensions on
phones and coarse pointers. The button's translated name includes the agent.
Give the surface an accessible title, support Escape to dismiss, and return
focus to the opening button on keyboard dismissal or explicit close. Desktop
also dismisses on outside interaction. Use all shipped locales and the
existing generated catalogs.

## Verification

Reducer tests cover Copilot with a detected native binary, native with managed fallback,
harness-owned updates, custom, unknown/missing data, and differing selected/observed versions.
Component tests cover opening details from a collapsed card, selected and
observed versions, missing metadata, and the conditional Diagnostics group.
Extend the existing desktop and mobile runtime identity and host CLI
Playwright cases. Verify compact cards, keyboard opening and dismissal,
touch drawer targets, focus return, long-path containment, and read-only
behavior. Inspect screenshots of the card and the open surface at both sizes.
