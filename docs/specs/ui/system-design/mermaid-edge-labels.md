---
status: draft
system: ui
created: 2026-12-15
requirements:
  - REQ-UI-MERMAID-RENDERING-001
owners:
  - kandev
---

# Mermaid edge labels

## Shared rendering boundary

[REQ-UI-MERMAID-RENDERING-001](../requirements/mermaid-rendering.md#req-ui-mermaid-rendering-001-mermaid-rendering)
covers shared normalization and preservation of source semantics (criteria 001.2 and 001.5).
Chat's `MermaidBlock` and the Tiptap Mermaid node view both call
`sanitizeMermaidCode` in `apps/web/components/shared/mermaid-utils.ts`.
Only the render input changes. Stored Markdown and the source shown on failure stay intact.

## Metadata boundaries

Before the label passes, separate leading YAML frontmatter and complete
`%%{...}%%` directives from the diagram text. Rejoin these spans unchanged
after quoting labels in the surrounding text. Escaped quotes inside metadata
follow its own syntax, so bracket, pipe and parenthesis text inside those
strings never becomes a diagram label.

## Delimiter ownership

During the edge pass, match a complete quoted label such as `|"calls"|`
including both delimiters and return it unchanged. Resume matching after
its closing pipe. In `A -->|"calls"| B -->|runs| C`, the middle node and
arrow remain outside both labels. A pipe inside the quoted text is literal.

Use a quoted alternative before the existing unquoted capture in the same
line-local replacement. Keep the quoted-range guard for pipes in other quoted
text. Apply the existing special-character rule only to the unquoted capture.
For example, a following `|a/b|` still becomes `|"a/b"|`. A second pass
preserves the result.

Mermaid treats backslashes inside quoted labels as literal characters. The next
quote closes the label even when a backslash precedes it, so `|"C:\"|` is one
quoted label. Quote-range discovery uses the same delimiter rule; otherwise a
trailing backslash can pair that quote with a later label and hide a following
`|a/b|` from quoting.

The sequence, bracket and parentheses passes keep their existing order.
Malformed input follows the existing render error path. This pass neither
probes the parser nor changes [Markdown boundary recovery](mermaid-markdown-boundaries.md).
