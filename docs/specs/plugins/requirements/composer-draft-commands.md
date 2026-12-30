---
status: active
system: plugins
created: 2026-12-29
---

# Composer draft commands requirement

## Requirements

### REQ-PLUGINS-COMPOSER-DRAFT-COMMANDS-001: Edit the draft by command

- **AC-PLUGINS-COMPOSER-DRAFT-COMMANDS-001.1:** On every composer surface, a plugin can insert one newline at the caret, clear the draft text, and undo its own changes. A plugin can feature-detect each optional operation.
- **AC-PLUGINS-COMPOSER-DRAFT-COMMANDS-001.2:** Undo reverts the latest change made through the same composer capability, and repeated calls revert earlier ones. Undo leaves the draft unchanged when no change is left or when the draft was edited after that change.
- **AC-PLUGINS-COMPOSER-DRAFT-COMMANDS-001.3:** Clear keeps attachments. Undo after a clear restores the text and its mention, command, and reference chips.
- **AC-PLUGINS-COMPOSER-DRAFT-COMMANDS-001.4:** Several operations called in one plugin callback act on the current draft in call order.
- **AC-PLUGINS-COMPOSER-DRAFT-COMMANDS-001.5:** A successful submission or a host replacement of the draft discards the undo history. An expired capability cannot change a replacement composer.
