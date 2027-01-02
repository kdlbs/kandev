---
status: active
system: ui
created: 2026-12-31
owners:
  - kandev
---

# Terminal Font Delivery Requirements

## Overview

The terminal font is saved for the user, but only its name. A device without that font
falls back to another one, with other letters and without icons. A phone cannot install
fonts at all. This capability delivers the two most common choices, so they look the same
on every device. It extends [terminal rendering](terminal-rendering.md), which owns colors
and contrast.

## Terminology

- **Delivered font:** Fira Code or JetBrains Mono, served by Kandev.
- **Delivered icons:** the subset of Nerd Font icons that Kandev already serves for
  [pasted prompts](prompt-paste-nerd-font-glyphs.md).

## Requirements

### REQ-UI-TERMINAL-FONT-DELIVERY-001: The chosen terminal font works on every device

**Intent:** A person picks a terminal font once and sees it on every device they open
Kandev on.

**User story:** As someone who uses Kandev on a computer and on a phone, I want my terminal
font on both, so that the terminal looks the same and prompt icons are readable.

#### Acceptance criteria

- **AC-UI-TERMINAL-FONT-DELIVERY-001.1:** When the chosen terminal font is Fira Code or
  JetBrains Mono, with or without Nerd Font icons, and the device does not have it, the
  terminal shall draw its text with the delivered font.
- **AC-UI-TERMINAL-FONT-DELIVERY-001.2:** With such a choice, the terminal shall draw the
  delivered icons at the size of the terminal text when no installed font has them. A
  colored background of the next character shall not cut them off.
- **AC-UI-TERMINAL-FONT-DELIVERY-001.3:** An installed font shall win over the delivered
  one. The browser shall not download a delivered text font when the device has the chosen
  font, or when another font or the default is chosen.
- **AC-UI-TERMINAL-FONT-DELIVERY-001.4:** When a delivered font arrives after a terminal
  opened, the terminal shall measure its letters again, fit its rows and columns, and
  report the new size to the shell. It shall keep its content and connection.
- **AC-UI-TERMINAL-FONT-DELIVERY-001.5:** Delivered fonts shall come from the Kandev origin
  together with their license, under a file name that changes with the content.
- **AC-UI-TERMINAL-FONT-DELIVERY-001.6:** The terminal font setting shall say which fonts
  work on every device. Saved choices shall keep their value.

### REQ-UI-TERMINAL-FONT-DELIVERY-002: Font changes reach open terminals

**Intent:** A person sees a new font choice at once and loses no terminal content.

**User story:** As someone adjusting the terminal font, I want open terminals to follow the
setting, so that I do not have to close and reopen them.

#### Acceptance criteria

- **AC-UI-TERMINAL-FONT-DELIVERY-002.1:** When the saved terminal font or font size changes,
  each open task, agent, and development-server terminal shall use the new value without a
  reload.
- **AC-UI-TERMINAL-FONT-DELIVERY-002.2:** The change shall keep the terminal's content,
  connection, running command, search, and keyboard shortcuts.
- **AC-UI-TERMINAL-FONT-DELIVERY-002.3:** After the change, a visible terminal shall fit its
  rows and columns and report a changed size to its shell. A hidden terminal shall do so when
  it is shown.

## Out of scope

- **Ligatures.** Terminals that draw with WebGL show every character on its own, also with
  an installed font. The plain renderer joins letters only at sizes where the letter width
  needs no correction. Delivering a font does not change either.
- **Other fonts.** Meslo, Hack, Cascadia Code, Source Code Pro, SF Mono, Ubuntu Mono and
  custom fonts still need an installed copy.
- **More icons.** Icons outside the delivered subset still need an installed Nerd Font.
- **Quick Terminal and agent login.** They use the application's own monospace font.
