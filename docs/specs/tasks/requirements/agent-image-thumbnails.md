---
status: draft
system: tasks
created: 2026-12-30
owners:
  - kandev
---

# Agent image thumbnails

## Overview

Agents often read or generate many images while they work. The conversation
shows these images as small thumbnails, so that a user can follow the work
without scrolling past full-size previews. A user can open a thumbnail and
step through the other images of the same turn.

[Tool result images](tool-result-images.md) owns delivery, identity, and
persistence of these images. [Shared image inspection](../../agents/requirements/shared-image-inspection.md)
owns Fit, Actual size, and dismissal in the preview.

## Terms

- **Agent image:** An image block in an agent message, from a tool result or
  from the agent's own message.
- **Image-only message:** An agent message that has agent images and no text or
  other rich content.
- **Strip:** Thumbnails of consecutive image-only messages, shown side by side.

## Requirements

### REQ-TASKS-IMAGE-THUMBNAILS-001: Compact agent images

**Intent:** Intermediate images stay visible without dominating the conversation.

#### Acceptance criteria

- **AC-TASKS-IMAGE-THUMBNAILS-001.1:** The conversation shall show each agent
  image as a thumbnail tile of fixed size, no more than 96px high, that contains
  the whole image without cropping or distortion. The tile size shall not change
  when the image loads.
- **AC-TASKS-IMAGE-THUMBNAILS-001.2:** When image-only messages of the same turn
  are consecutive in the conversation, their thumbnails shall appear side by side
  in arrival order and wrap to further lines when the width is full. Several
  images in one message shall use the same layout.
- **AC-TASKS-IMAGE-THUMBNAILS-001.3:** Any other visible conversation entry
  between two images, the unread divider, and a turn change shall end the strip.
- **AC-TASKS-IMAGE-THUMBNAILS-001.4:** An image that arrives while the turn runs
  shall join the current strip without moving earlier thumbnails or closing an
  open preview. Reload shall produce the same strips.
- **AC-TASKS-IMAGE-THUMBNAILS-001.5:** An unavailable image shall keep its place
  as a tile of the same size with the localized unavailable notice. It shall not
  affect other tiles.
- **AC-TASKS-IMAGE-THUMBNAILS-001.6:** An image-only message shall not show the
  message action row. Messages with text shall keep their text and action row,
  with their images as thumbnails below the text.
- **AC-TASKS-IMAGE-THUMBNAILS-001.7:** The behavior shall be the same for every
  agent and ACP protocol version. User attachments, rich output, Markdown images,
  and clarification images shall keep their current presentation.
- **AC-TASKS-IMAGE-THUMBNAILS-001.8:** On phones, each tile shall be a touch
  target of at least 44px in both axes, and a strip shall not cause horizontal
  scrolling.

### REQ-TASKS-IMAGE-THUMBNAILS-002: Navigation between images

**Intent:** A user can compare the images of a turn without closing the preview.

#### Acceptance criteria

- **AC-TASKS-IMAGE-THUMBNAILS-002.1:** Opening a thumbnail shall show that image
  in the shared preview. When the turn has more than one available image loaded,
  the preview shall offer Previous and Next controls and show the position, such as
  "3 of 12". Images from all strips of the turn shall be included in
  conversation order.
  On devices with hover, the controls shall appear while the pointer is over the
  image or a control has keyboard focus. On touch devices they stay visible.
- **AC-TASKS-IMAGE-THUMBNAILS-002.2:** The Left and Right arrow keys, and a
  horizontal swipe in Fit, shall also step between images. In Actual size, arrow
  keys on the focused image region shall scroll it and a drag shall not step.
- **AC-TASKS-IMAGE-THUMBNAILS-002.3:** Navigation shall stop at the first and
  last image. Each step shall start in Fit.
- **AC-TASKS-IMAGE-THUMBNAILS-002.4:** When another image arrives while the
  preview is open, the shown image shall stay and the total shall update.
- **AC-TASKS-IMAGE-THUMBNAILS-002.5:** Dismissal shall return focus to the
  thumbnail that opened the preview and shall not move the conversation.
- **AC-TASKS-IMAGE-THUMBNAILS-002.6:** Each thumbnail shall have an accessible
  name that includes its position in the turn. With one image, the preview shall
  show no navigation controls.

## Out of scope

Hiding images that the agent later repeats in rich output, server-side
thumbnail files, a user preference for thumbnail size, navigation across turns
or into history that is not loaded, zoom levels beyond Fit and Actual size, and
strips outside the task and quick chat conversation.
