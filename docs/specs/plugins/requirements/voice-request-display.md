---
status: active
system: plugins
created: 2026-12-27
owners:
  - kandev
---

# Voice request display

## Requirements

### REQ-PLUGINS-VOICE-REQUEST-DISPLAY-001: Voice request display

**Intent:** Let people read and reuse voice prompts without copying internal request identifiers.

#### Acceptance criteria

- **AC-PLUGINS-VOICE-REQUEST-DISPLAY-001.1:** Chat, queued previews, editing and history hide a terminal voice request UUID from the Voice plugin.
- **AC-PLUGINS-VOICE-REQUEST-DISPLAY-001.2:** Editing preserves the original identifier for dispatch. Other sources and literal text are unchanged.
