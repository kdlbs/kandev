---
status: draft
system: canvases
requirements:
  - REQ-CANVASES-DEFAULT-AVAILABILITY-001
created: 2026-09-25
owners:
  - kandev
---

# Canvas Default Availability System Design

## Purpose and boundaries

This design graduates the existing canvas composition and entry paths. It does
not change the canvas lifecycle in [agent-authored web apps](agent-authored-web-apps.md)
or the Plugins-owned [isolated runtime](../../plugins/system-design/isolated-web-app-contributions.md).
The initial off-by-default decision in
[ADR-2026-08-26](../../../decisions/2026-08-26-plugin-backed-web-app-canvases.md)
describes first delivery. [Installation controls](../../platform/system-design/runtime-control-rollout.md#installation-controls) owns stable presentation.

## Requirement mapping

REQ-CANVASES-DEFAULT-AVAILABILITY-001 maps to the following composition and verification rules.

## Composition and verification

Keep true defaults in prod, dev and E2E, the live FeaturesConfig.Canvases field, registry definition, environment binding, SQLite override and frontend feature projection. Never append this live identity to the retired list. On restart resolve environment over saved override over profile. Keep service construction, MCP, HTTP, WebSocket, SSE, background work and desktop and phone navigation gated. Preserve sandbox, package validation, authorization, scope and grant checks when enabled.

Verify both opt-out sources across upgrade and restart. Confirm no authoring tools, direct access or task and workspace destinations while off. Reset to restore authorized creation, publication, viewing, promotion, grant review and failure recovery without auto-execution. [Order 03](../../../plans/runtime-control-rollout/task-03-controls.md) supersedes the cancelled retirement.
