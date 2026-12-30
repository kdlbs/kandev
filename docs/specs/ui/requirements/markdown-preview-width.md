---
status: active
system: ui
created: 2026-12-29
owners:
  - kandev
---

# Markdown preview width requirements

## Overview

Readers can use extra panel space for tables and diagrams while keeping shorter lines for prose.
UI owns this presentation preference across Files and expanded Review. It applies whenever
Markdown is rendered, independently of the [initial file mode](markdown-default-preview.md).

## Requirements

### REQ-UI-MARKDOWN-PREVIEW-WIDTH-001: Account preview width

#### Acceptance criteria

- **AC-UI-MARKDOWN-PREVIEW-WIDTH-001.1:** Settings > Preferences > Terminal & Editors shall offer a localized Markdown preview width selector beside the Markdown opening preference. Keyboard and touch users shall be able to choose Compact, Wide or Full even when automatic Preview is off. Phone controls shall fit without page overflow and offer a 44px touch target.
- **AC-UI-MARKDOWN-PREVIEW-WIDTH-001.2:** After a successful Save, open and newly rendered file and Review fragment previews shall immediately use the same maximum content width. Compact caps the body at 48rem, Wide at 64rem and Full uses all available inner space. At a 16px root these caps are 768px and 1024px. All modes shall shrink to narrower panels without changing the selected mode, file edits or Review fragments.
- **AC-UI-MARKDOWN-PREVIEW-WIDTH-001.3:** Each user's saved choice shall survive reload, restart and unrelated settings changes. New users and missing, empty or unrecognized preferences shall display Compact in Settings and both previews.
- **AC-UI-MARKDOWN-PREVIEW-WIDTH-001.4:** Unsaved changes shall leave previews unchanged. Reset shall restore the saved choice. A failed Save shall retain the draft with visible feedback and allow retry without losing the previous saved width. A newer width selected while Save is pending shall remain as a draft after the response, even when it matches the previously saved width.

## Out of scope

Toolbar shortcuts, per-file overrides, source wrapping, chat Markdown, panel resizing behavior and changes to [Review extraction](review-markdown-preview.md).
