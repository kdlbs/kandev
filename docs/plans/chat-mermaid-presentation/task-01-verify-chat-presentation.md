---
id: "01-verify-chat-presentation"
title: "Verify streaming continuity and diagram readability"
status: done
wave: 1
depends_on: []
plan: plan.md
requirements:
  - REQ-UI-MERMAID-RENDERING-005
system_design:
  - ../../specs/ui/system-design/chat-mermaid-presentation.md
acceptance_criteria:
  - AC-UI-MERMAID-RENDERING-005.1
  - AC-UI-MERMAID-RENDERING-005.2
---

# Verify streaming continuity and diagram readability

Append prose after a closed Mermaid fence while chat motion is enabled. Assert that the same SVG stays mounted through animation and after it settles.

Render a Gantt chart with a completed task whose label fits inside its bar. In dark mode, assert both the label and bar use the contrasting palette. Verify compact command disclosure at desktop and mobile widths.
