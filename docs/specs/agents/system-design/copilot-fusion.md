---
status: current
system: agents
requirements:
  - REQ-AGENTS-COPILOT-FUSION-001
---

# Copilot Fusion profile system design

## Ownership and mapping

`REQ-AGENTS-COPILOT-FUSION-001` uses [profile discovery](profile-capability-discovery.md)
for runtime identity and [profile launch flags](copilot-context-tier.md) for
persistence. The profile owns the request. [Session feedback](session-configuration-feedback.md)
owns effective settings.

## Runtime choices (001.1, 001.4)

In the authorized Copilot profile discovery path, resolve the same managed
runtime version as the profile probe. Run syntax-only help with the host
toolchain environment, never profile variables or provider tokens. On
Windows, resolve npm shims to the qualified Node/npm entry point without a
command shell. Reuse the bounded
runner and managed npm preparation used by `copilotplugins/compatibility.go`.
Use the executable without its ACP suffix for `help config`. Never run a
separate PATH installation or read global settings files. Skip unsupported
launch contexts rather than returning another runtime's catalog.

For the observed CLI contract, extract only the quoted enumeration from
the explicit `fusionTier` setting declaration. Reject malformed or ambiguous
lists, duplicates, excessive lengths and non-identifier tokens. Do not parse
`autoTier`, infer tiers from repeated Auto entries or forward help prose.
Help lists accepted spellings, not account entitlements. Scope results to
the existing profile context revision and runtime. Refresh invalidates them.
Return optional `copilot_fusion_tiers` IDs in `DynamicModelsResponse` only
for this profile path, separate from `models` and `config_options`. Missing
or unusable evidence yields no new Fusion choices, never a default list.
Do not block normal model discovery on a failed help call. A failed selected
launch must still permit removal or refresh of its saved preference.

## Profile and launch (001.2, 001.3)

Reuse one enabled, canonical `cli_flags` entry with token sequence
`--model fusion --fusion-tier <id> --reasoning-effort none`. The last pair
overrides inherited effort only in this process. Use `cliflags.Tokenise`
and the web CLI flag helpers; match the entire entry, never substrings.
Treat an identical pre-existing entry as the same preset. Keep it out of
the editable custom list without dropping it when other entries change.
Preserve all unrelated entries, order and disabled flags. Do not interpret
arbitrary multi-flag strings as presets.

Apply the tier, `model=auto` and removal of model-specific `reasoning_effort`
in one draft patch. Keep mode and unrelated options intact even when the
Fusion session reports no model options. Restore the
pre-selection draft on cancellation before choosing a tier. An ordinary
model selection replaces the preset. Do not inject a `fusion` ACP value,
reapply saved model effort from the options resolver, or rewrite the user's
Copilot home. Keep existing model policy and fallback validation. Reject
conflicting enabled model, tier or effort arguments, passthrough and
incompatible explicit launch overrides with actionable feedback before
start. Check tokenized split and equals forms in the effective configuration.
Validate fresh and replacement launches, not reconstruction of an already
running Copilot process during backend adoption.

Use the established profile flag preview, discovery and lifecycle argument
paths. Check the actual provider response on refresh and startup; surface
sanitized failures and preserve user edits. Never silently retry without
the request. Do not claim the selected tier ran based on accepted argv,
an Auto model ID or an uncorrelated event.

## Presentation and recovery (001.1-001.4)

Compose the full profile's Start model picker with a local Fusion choice
and a segmented control inside the picker. Use a provider-neutral footer
slot and keep shared catalogs unchanged. Use runtime IDs, a localized tier label and a
[Learn more](https://docs.github.com/en/copilot/concepts/models/copilot-fusion)
link. Show the requested tier in the trigger. Use the
same draft state on phone, full-width stacked fields and existing touch
picker, without a new scroll region. Keep the saved ID visible when options
are missing. Distinguish loading, failed discovery, a no-longer-listed
request and provider refusal. Do not offer unavailable IDs as new choices.
Keep the selected radio mounted during tier-triggered discovery so keyboard
focus stays in the group. Disable other tiers until the new list arrives.
Place unavailable-tier recovery in a full-width row below model and mode
so that it cannot change the alignment of either selector or Refresh.
