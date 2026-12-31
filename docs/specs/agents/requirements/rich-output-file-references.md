---
status: draft
system: agents
created: 2026-12-30
owners:
  - kandev
---

# Rich output file references

## Overview

A file card in rich output refers to a workspace file. When the file cannot be
found, the agent must learn it in time to correct the reference, and the user
must see the cause. This matters most in a workspace with several repositories,
where a path without its repository points outside each of them.

The [rich output catalog](agent-rich-output.md) owns the card and its reads.
[Publication](rich-output-publication.md) owns delivery.

## Requirements

### REQ-AGENTS-RICH-OUTPUT-FILES-001: Visible missing files

**Intent:** An agent can correct a wrong file reference, and a user knows why a
preview is empty.

#### Acceptance criteria

- **AC-AGENTS-RICH-OUTPUT-FILES-001.1:** When an accepted presentation has a file
  preview whose file does not exist, the tool result shall still report success
  and shall also contain a warning that identifies each affected element.
- **AC-AGENTS-RICH-OUTPUT-FILES-001.2:** When the workspace has several
  repositories, the warning shall list the valid repository names and tell the
  agent to set `repo` and send the preview again. An unknown repository name
  shall produce the same warning. When the workspace has no named repositories
  and the agent set `repo`, the warning shall tell the agent to omit it.
- **AC-AGENTS-RICH-OUTPUT-FILES-001.3:** Kandev shall not select a repository for
  the agent, even when only one repository contains the path.
- **AC-AGENTS-RICH-OUTPUT-FILES-001.4:** The warning shall not appear when each
  file exists or when Kandev cannot determine whether it exists. The check shall
  not delay or prevent publication, and shall not put the warning, file content,
  or absolute host paths into the conversation.
- **AC-AGENTS-RICH-OUTPUT-FILES-001.5:** Tool discovery and the authoring guide
  shall state that `repo` is necessary in a workspace with several repositories
  and that `path` is then relative to that repository.
- **AC-AGENTS-RICH-OUTPUT-FILES-001.6:** When a card's file does not exist, the
  card shall show a localized message that the file was not found. Other failures
  shall keep the general unavailable message. A later expansion shall read the
  file again. The behavior shall be the same on desktop and phone.

## Out of scope

Repair of cards that already exist, a file picker in the card, CSV sources, which
already fail the call when they cannot be read, and Markdown file links.
