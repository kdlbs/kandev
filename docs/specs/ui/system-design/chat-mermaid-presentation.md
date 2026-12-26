---
status: current
system: ui
created: 2026-12-21
requirements:
  - REQ-UI-MERMAID-RENDERING-005
owners:
  - kandev
---

# Chat diagram presentation

Chat uses the same synchronous Markdown renderer before, during, and after prose animation. The element tree retains the diagram component during those transitions. The diagram component preserves the injected SVG markup until a new render completes.

Derive the Mermaid palette from the active light or dark mode. Give completed Gantt bars a fill that contrasts with their inside labels in both modes.

Compact command rows pair the existing disclosure chevron with a framed terminal icon so readers can distinguish the control from the command type.
