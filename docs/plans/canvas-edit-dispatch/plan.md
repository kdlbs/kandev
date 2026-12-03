---
created: 2026-12-03
status: done
requirements:
  - REQ-CANVASES-AGENT-WEB-APPS-004
system_design:
  - ../../specs/canvases/system-design/agent-authored-web-apps.md
legacy_specs: []
---

# Fix plan for repeated canvas edit sessions

One click on Edit canvas created ten Quick Chats and ten releases on the
reported instance. A direct POST returned an empty reply after 113 seconds.

The edit handler waits for the full agent turn because it passes
`dispatchOnly=false` to `PromptTask`. A turn can exceed the server's 30-second
write timeout. The client can retry after the connection closes without a
response. Each replay can create another Quick Chat and publish a release.

The existing [canvas requirement](../../specs/canvases/requirements/agent-authored-web-apps.md)
covers the launch. The [system design](../../specs/canvases/system-design/agent-authored-web-apps.md#quick-chat-editing)
defines source materialization and the edit session's publish authority.

| Order | Work order | Status |
| --- | --- | --- |
| 1 | [Return after prompt dispatch](task-01-dispatch-prompt.md) | done |

The repair covers prompt dispatch and a read-only audit of comparable HTTP
paths. Request idempotency, fallback prompt text, and release retention are
outside this work order.

The route still waits for workspace startup and source copying. If either
exceeds the write deadline, a retry can still create an extra Quick Chat.
