---
status: draft
system: agents
requirements:
  - REQ-AGENTS-PROFILE-PAGE-001
---

# Agent Profile Settings Page System Design

## Composition

`AgentProfilePage` and its `ProfileEditor` keep the draft, save contributor, external-change handling, and WebSocket reconciliation.
Only `ProfileEditorHeader`, `ProfileEditorBody`, and the field presentation change.

| Group | Content | Existing source |
| --- | --- | --- |
| (no heading) | Name; Enabled on phones | `ProfileNameField`, header switch |
| Model | Start model, start mode, unavailable model, thinking and agent-specific model options | `profile-model-fields.tsx` |
| Permissions | Auto-approve and agent permission settings | `profile-form-fields.tsx` |
| Launch options | Disclosure rows and terminal mode | Flag, environment, provider, prefix, preview, and MCP editors |

Agent-specific sections, such as Copilot plugins and Cursor MCP preferences, become disclosure rows in Launch options.
Login and alias-conflict notices stay above the group that they affect.
`profile-form-fields.tsx` is shared with onboarding and profile creation. Both use the same groups, so the component does not gain a second layout mode.

## Disclosure rows

Add `SettingsDisclosureRow` beside `SettingsRow`. It renders a button with `aria-expanded`, a summary, and its content below.
Use the same component for other settings pages that need a rare option in place.
Content is always mounted and hidden while closed, so summaries, drafts and save contributors exist before and after opening.
A closed row shows Unsaved when its contributor or the page draft it edits differs from the saved profile.

Editors publish their summary to the owning row. MCP state loads with the page, and its summary shows loading and failure.
`onInvalid` and the settings target disclosure event open the row before focus moves.

## Unavailable model choice

The stored fields stay `fallback_model`, `auto_fallback`, and `require_exact_model`. One pure function derives the visible choice, in this order:

| Stored state | Choice |
| --- | --- |
| `require_exact_model` | Stop with an error |
| `auto_fallback` | Choose automatically |
| `fallback_model` is set | Use another model |
| None | Use the executor default |

Selecting a choice writes both flags. Only "Use the executor default" clears `fallback_model`.
"Use another model" with no stored model shows an empty picker and a field error on save, because the stored state would otherwise mean the executor default.
When the user opens and saves a profile without touching this choice, all three stored fields keep their values, including dormant ones.
The Office CLI profile editor keeps its own controls.

## Phone behavior

The closest shipped surface is the Agents list with its page actions menu. The page keeps one scroll region.
Editors open in place because they are short lists. Full dialogs inside them use the shared sheet.

## Verification

Unit tests cover the mapping in both directions and dormant values. Component tests cover summaries, mounted drafts, and opening on error.
Existing agent-specific browser tests prove that every option stays reachable after their selectors change.

## Related contracts

- [Settings composition](../../ui/system-design/settings-composition.md)
- [Settings forms](../../ui/system-design/settings-forms.md)
- [Model fallback](no-silent-model-fallback-01.md)
