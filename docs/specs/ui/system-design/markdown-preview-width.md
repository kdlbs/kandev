---
status: current
system: ui
requirements:
  - REQ-UI-MARKDOWN-PREVIEW-WIDTH-001
---

# Markdown preview width system design

UI owns the shared reading layout. The following sections map REQ-UI-MARKDOWN-PREVIEW-WIDTH-001 to the existing settings and preview boundaries.

## Account contract (.3)

Follow [ADR 0041](../../../decisions/0041-backend-owned-portable-user-settings.md).
Extend user settings JSON with the string markdown_preview_width. Use MarkdownPreviewWidth in the Go model,
DTO, controller and service. Initialize compact in the default settings and normalize stored null,
empty, missing and unknown values to compact. Accept compact, wide and full. Normalize explicit
empty or unknown strings to compact on write. A pointer in the update request preserves the current
value for omitted or null fields. Use existing authorization and JSON persistence without a migration.

Return the effective value through settings reads, mutation responses, update events and boot mapping.
Register the string in the [domain catalog](../../../decisions/2026-09-08-domain-owned-settings-catalog.md)
and the Editors discovery group. Regenerate both snapshots. In lib/ssr/user-settings.ts map the wire
field once into the markdownPreviewWidth union for boot, save and live events. Use compact for unloaded
state and legacy initial payloads. Retain the current value for absent fields in partial updates.

## Settings lifecycle (.1, .4)

Follow [ADR 0046](../../../decisions/0046-settings-route-save-coordinator.md).
Reuse the Editors SettingsRow and select pattern directly after the Markdown opening switch.
Associate label and help with the control, register its discovery target and localize labels,
help and choices through settings in every supported locale. Keep stable lowercase wire tokens.
Wrap help and stack the selector on phones. Retain the fixed route actions and focus treatment.

Include width in the Editors draft, dirty comparison, revision and Reset. Send changed width
with the existing user settings PATCH. Use the store as the width baseline. A clean selector follows incoming
settings immediately. Keep a differing local choice until Reset or a matching saved value.
While a save is pending, retain newer user selections independently of whether they match the
pre-save baseline. Apply the authoritative response to the store, then compare the retained draft
with the updated baseline. On failure keep the old store and baseline, show the existing save error
and leave the draft available for retry.

## Reactive layout (.2)

Use a shared selector hook subscribing to state.userSettings.markdownPreviewWidth via useOptionalAppStore with a compact fallback outside the provider
inside MarkdownPreviewContent and ReviewMarkdownDiffPreviewContent. Return static Tailwind classes
max-w-3xl by default, max-w-5xl for wide and max-w-none for full. Apply only to the existing
markdown-body wrappers. Keep block sizing, padding, scroll owners, comment refs and fragment keys.
The partial notice stays outside the Review body. No remount, file read, global style change,
new event or telemetry is needed. Verify computed limits and actual reflow in both mounted consumers.
