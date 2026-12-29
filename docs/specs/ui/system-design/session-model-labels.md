---
status: current
system: ui
requirements:
  - REQ-UI-SESSION-MODEL-LABELS-001
---

# Model labels for named task sessions

## Purpose and boundaries

UI composes navigation titles from existing per-session state. The agent controls
model selection and Tasks owns the saved name. Neither needs a new field.

## Requirement mapping

REQ-UI-SESSION-MODEL-LABELS-001 maps to navigation composition (.1), legacy
display and editing (.2), agent guidance (.3), and labels that do not depend on
opening the session (.4).

## Navigation composition

In `apps/web/components/task/session-tab-title.ts`, reuse the existing model
resolution order for a given session ID. Prefer live session model state, then
a live active-model update, then model config and the profile snapshot. Derive a
readable label using the existing options.
When any session, named or unnamed, has no in-memory model entry, reconstruct
one from its persisted session metadata with the policy-aware
`buildSessionModelsState`. The task session list already carries the current
model ID and label, so this needs no extra read. The summary label resolves from
the model catalog first, then from the model config option whose options list the
current model ID, so a model listed only there keeps its name. A live store entry
remains authoritative over summary metadata. With no model available, keep the raw
custom name for a named session and each surface's profile or snapshot fallback
for an unnamed one until state arrives.

The profile label describes how a session was started, not what it runs now.
Using it while a persisted model is known makes the label change when opening
the session hydrates its live model entry.

Subscribe to per-session changes in `session-tab.tsx`, `preview-session-tabs.tsx`,
`mobile/mobile-sessions-section.tsx` and `session-reopen-menu.tsx`. Use the same
composition for visible and accessible navigation labels, including the active
phone trigger. Accept the row's saved name when a preview has only summary data.
Use the same title for the Dockview panel title and the tab, for named and
unnamed sessions, so the two title writers cannot disagree.
Keep `use-sender-task-badge-model.ts` on custom-name-first attribution per
[message attribution](../requirements/same-task-agent-message-attribution.md)
by separating navigation composition from the shared sender lookup. Unnamed
senders keep using the shared lookup and gain the same persisted-model fallback.

## Legacy display and editing

Split at the first literal ' · ' only. Compare the entire leading segment
case-sensitively with the resolved model label and known display names from
this session's model options and model config choices. Include the confirmed
historical literal 'Opus 5.6' when missing from the catalog. Session summaries
persist only the current model label, so an unrecognized old model prefix cannot
be identified safely and remains in the composed label. Require a nonblank
suffix. Remove at most one matching segment for display, then prepend the live
label. Keep other text verbatim. This conservative rule can retain obsolete
unknown models or hide an intentionally model-shaped prefix in navigation.
Always show the original saved value in rename for named sessions. Never send
a rename on model change. Keep existing text escaping, clipping and full
accessible labels. No new permissions, logging, migration or network reads.

## Agent guidance

Describe the optional name as a purpose such as 'Mobile UX alternatives'
without a model in the spawn tool parameter and compact Kandev prompt.
Preserve existing launch authorization, validation and storage. Treat names
from older clients as ordinary text and apply the same display rules.
