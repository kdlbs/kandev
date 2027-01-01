---
status: active
system: tasks
created: 2026-12-27
owners:
  - kandev
---

# Tool result images

## Overview

Tasks owns the persisted conversation and its attachments. Images returned by
agent tools must be visible in that conversation, including after reload.
Platform delivery supplies events; UI supplies the existing image viewer.
[Agent image thumbnails](agent-image-thumbnails.md) defines their size, grouping,
and navigation.

## Requirements

### REQ-TASKS-TOOL-IMAGES-001: Visible tool images

**Intent:** Users can inspect generated images without decoding tool output.

#### Acceptance criteria

- **AC-TASKS-TOOL-IMAGES-001.1:** When a tool returns a supported valid image,
  the conversation shall show it outside collapsed tool details on desktop and
  phone, with the existing image preview interaction.
- **AC-TASKS-TOOL-IMAGES-001.2:** Reload and repeated delivery shall preserve
  each distinct image once under its original session and turn, including a
  terminal result arriving after the text answer.
- **AC-TASKS-TOOL-IMAGES-001.3:** Invalid or unavailable images shall
  produce an explicit unavailable outcome without corrupting other images or
  text, revealing base64 in the tool preview, or starting a new turn.
- **AC-TASKS-TOOL-IMAGES-001.4:** Text-only tools and existing message images
  shall retain their behavior. A supported image shall remain usable without
  access to the agent machine's local filesystem.
- **AC-TASKS-TOOL-IMAGES-001.5:** The outcome shall be the same for every
  supported ACP protocol version, and for images in assistant messages.
- **AC-TASKS-TOOL-IMAGES-001.6:** A decodable image above the delivery limit
  shall appear as a reduced preview. PNG, JPEG, GIF and WebP images shall appear
  even when the agent reports a wrong media type.

## Out of scope

New generation providers, audio/video rendering, automatic recovery of already
truncated historical results, and fetching arbitrary image URLs.
