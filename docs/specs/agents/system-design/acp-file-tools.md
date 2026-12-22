---
status: draft
system: agents
requirements:
  - REQ-AGENTS-ACP-FILE-TOOLS-001
---

# ACP file and search tool design

## Purpose and requirement mapping

REQ-AGENTS-ACP-FILE-TOOLS-001 spans provider interpretation (criteria 1–3),
mutation identity and durable delivery (3–5), and chat (6–7). Keep provider
knowledge in the ACP adapter under [ADR 0044](../../../decisions/0044-acp-agent-compatibility-dialects.md).
The task service retains its message and removal policy. No new transport,
database table, public endpoint or provider configuration is needed.

## Provider interpretation

Use the existing agentEnrichers registry in the ACP transport and add the
Antigravity entry. NormalizeToolCall and EnrichFromToolCallUpdate must accept
the same evidence. Track tool identity from the initial name and metadata
across updates lacking a name. Keep the provider title for fallback display.
The common path never parses a title into an actionable file path.

- OpenCode supplies path or filePath, oldString/newString and write content.
  Claude supplies file_path, old_string/new_string and staged content. Accept
  content only for a recognized write. A write alone proves a full write,
  not that the destination was absent. Use create for affirmative creation,
  replace for full writes of unknown prior state, and patch for edits.
- Both can send offset and limit separately. Preserve valid positive integral
  values even if a later frame omits the path. Antigravity read_file sends
  Path, StartLine and inclusive EndLine. Compute limit as end minus start
  plus one after bounds checks. Reject overflow, reversed ranges and invalid
  numbers. Preserve existing selector handling and multi-file range isolation.
- Bind Antigravity Target and Replacement to Path on edits, Content on
  write_file. Accept canonical ACP locations and associated diff paths.
  Prefer structured fields over title hints. For grep map the query and
  include filter separately to CodeSearchPayload.Query and Glob, keeping Path
  and existing Pattern compatibility. Glob-only tools populate Glob without
  inventing a query. Preserve the tool identity for late pattern updates.
- In codexSearchTitleHints recognize the complete quoted form
  `Search for 'needle_old' in .` before the existing generic fallback.
  Preserve literal spaces and embedded " in " inside quotes. Reject ambiguous
  quoting and never overwrite parsed command evidence with a hint. Shell
  commands remain shell events when the provider supplies only execution.

## Mutation identity and delivery

In adapter_tools.go feed initial content and later content through the same
merge logic. Use existing session, generation and tool-call correlation, with
no global cache. Merge present fields into an owned snapshot, cloning before
publication. In acpv2/tools.go reuse the normalizer for represented fields and
the existing projection lifetime for updates, chunks and replay. Respect the
wire version's available fields. Do not infer missing v2 data from v1 probes.

Keep ModifyFilePayload.FilePath as the first target for old readers. Add optional
file_path to FileMutation for multi-file entries. Unscoped legacy mutations
inherit the parent. Fill every multi-file entry explicitly and keep NewPath
for rename destinations. Preserve ACP array order, sort map keys on first
observation, append new targets and group by exact source path. Keep separate
hunks within a file by provider identity or position in a complete snapshot.
Repeated snapshots replace corresponding entries. Do not append duplicates,
associate unrelated locations by index or guess identity across conflicting
paths. Keep ambiguous details out of actionable entries and show an omission.
Use the existing mutation types, including delete and rename, only with
matching evidence. Empty new text alone never proves deletion.

For one change prefer a confirmed provider diff over a generated replacement
and a later complete contextual diff over an earlier snippet. Compare only
matching paths and changes, never rank by byte length alone. Status-only
frames preserve data. A failed operation retains its attempted scope and error.
Keep only the selected bounded body. Represent verified complete per-file
counts as optional additions and deletions on the corresponding mutation
when guaranteed by explicit totals or complete before/after evidence.
Suppress totals for overlapping or partial hunks, synthetic fragments and
truncation. Count actual changed lines excluding diff headers and context.
For writes distinguish explicit empty input from missing or removed content
with a verified line count, treating a final newline as a terminator.

## Persistence, safety and recovery

Carry the additive fields through streams JSON, clone, prepareModifyFile,
tightening, orchestration, task metadata, WebSocket and history reads. Apply
existing path, mutation and aggregate limits before delivery. Preserve the
omission notice if a limit hides entries. Never advertise complete totals for
omitted data. Keep bodies exclusively in existing mutation fields so the
task payload reducer scrubs every entry. Removed-message rendering takes
precedence over any detail fallback. Older messages require no migration.
No raw inputs, extra body copies, sensitive log fields or path metric labels.
Use existing local ACP diagnostics for matching tool IDs and sanitized fixtures
for regression checks. Scope transient evidence to existing call cleanup.

## Chat

Align web diff and chat types. Reuse ToolEditMessage, read and search rows,
workspaceRelativeFilePath and the existing file opener. Derive a localized
action and relative target from structured facts once. Preserve informative
fallback titles without duplicating paths. Unknown targets stay plain text.
Group multiple targets in one expandable call, selecting each file's own
diff and start line. Show a rename destination separately. Apply existing
worktree containment to each action, including deleted and external paths.
Separate expansion and file buttons, provide accessible names, visible focus
and touch actions. Wrap long paths on phones. Localize plurals and labels in
all supported locales. No new provider branches in React.
