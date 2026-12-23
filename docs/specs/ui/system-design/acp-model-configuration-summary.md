---
status: current
system: ui
requirements:
  - REQ-UI-ACP-MODEL-CONFIGURATION-SUMMARY-001
---

# Chat model summary

## Ownership

[ACP model summary](../requirements/acp-model-configuration-summary.md) criteria 001.4 through 001.6 govern the closed chat button. Both toolbar layouts use `ModelSelector` in `apps/web/components/task/model-selector.tsx`. It alone requests the changed-values summary. Replace that request with a chat-specific presentation in `apps/web/components/model-config-selector.tsx`. Preserve the shared all-values default. Remove unused changed-only plumbing after checking callers. Criteria 001.1 through 001.3 retain their existing persistence and comparison behavior outside this button.

## Resolve the two display values

Use the existing authoritative selection and model option lookup. Keep the resolved agent identity independent of icon visibility in `useSessionModelResolver`. For the built-in opencode agent only, format the selected human-readable name before appending existing pairing and localized fallback annotations. OpenCode 2.6.3 supplies a flat name such as `OpenCode / Big Pickle` alongside a separate value `opencode/big-pickle`. Take the remainder after the first exact spaced slash only when both sides contain text. Preserve raw fallbacks and unknown formats. A connector containing that delimiter is inherently ambiguous in this flat format. Retain the full original name in details.

Derive effort on each render from the current usable non-model selects. Require exactly one categorized `thought_level` and a nonblank current value. Resolve the provider value label with the existing raw fallback. Follow [session setting semantics](../../agents/system-design/session-setting-semantics.md). Never match option titles, positions or IDs. Ignore baseline availability and discard absent options immediately. Preserve the existing unknown-model placeholder without orphan effort.

## Layout and interaction

Within the same button use a shrinkable single line, a truncating model span and a muted effort span separated by gap-1.5. Inherit typography, bound unusually long effort and reserve space for the icon and trailing affordance. Preserve the existing phone action hit area, inline width constraints and mode-only fallback. Keep the accessible button name, focus behavior, loading and disabled states. Desktop hover or focus and the phone picker expose full values using original options (001.7 and 001.8). Preserve IDs for duplicate display names. No store, protocol, baseline, message attribution, tab title or profile changes.

## Verification

Exercise default and changed effort, replacement, ambiguity, recovery and connector collisions in selector tests. Inspect computed typography, contrast, truncation and adjacent controls across desktop and phone. Confirm selection and reload preserve identity.
