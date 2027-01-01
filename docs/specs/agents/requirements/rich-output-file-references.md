---
status: active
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
where a path without its repository points outside each of them, and when an agent
saves a file beside its checkout instead of inside it.

The [rich output catalog](agent-rich-output.md) owns the card and its reads.
[Publication](rich-output-publication.md) owns delivery.

## Requirements

### REQ-AGENTS-RICH-OUTPUT-FILES-001: Visible missing files

**Intent:** An agent can correct a wrong file reference, and a user knows why a
preview is empty.

#### Acceptance criteria

Criteria 001.1, 001.2 and 001.4 are superseded by
REQ-AGENTS-RICH-OUTPUT-FILES-002. They stay for traceability.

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

### REQ-AGENTS-RICH-OUTPUT-FILES-002: No card for a missing file

**Intent:** The conversation never receives a card that is broken from the start,
and the agent learns how to correct the call.

#### Acceptance criteria

- **AC-AGENTS-RICH-OUTPUT-FILES-002.1:** When a file preview names a file that does
  not exist at the time of the call, the tool shall return an error and shall
  publish nothing, including the other elements of the presentation.
- **AC-AGENTS-RICH-OUTPUT-FILES-002.2:** The error shall identify each affected
  element, state that nothing was published, and state where paths start. With
  several repositories it shall list the valid names and ask for `repo`. An unknown
  repository name shall produce the same error. When the workspace has no named
  repositories and the agent set `repo`, the error shall ask the agent to omit it.
- **AC-AGENTS-RICH-OUTPUT-FILES-002.3:** When each file exists, or when Kandev
  cannot determine whether it exists, the tool shall publish as before. The error
  shall not contain file content or absolute host paths.
- **AC-AGENTS-RICH-OUTPUT-FILES-002.4:** When the agent corrects the call, the
  conversation shall contain one card. The rejected call shall appear only as a
  failed tool call.

### REQ-AGENTS-RICH-OUTPUT-FILES-003: Previews from the task artifacts folder

**Intent:** An agent can show a screenshot from its
[task artifacts folder](../../tasks/requirements/task-artifacts.md) without
copying it into a repository.

#### Acceptance criteria

- **AC-AGENTS-RICH-OUTPUT-FILES-003.1:** When the task has an artifacts folder, a
  file preview or CSV source with a path that starts with `.kandev-artifacts/` and
  no `repo` shall read that folder, with one or several repositories.
- **AC-AGENTS-RICH-OUTPUT-FILES-003.2:** The card, **Open file**, download and
  plugin viewers shall read the same file, on desktop and phone. A plugin viewer
  shall not ask for external-file permission for it.
- **AC-AGENTS-RICH-OUTPUT-FILES-003.3:** A file with the same path inside the
  workspace shall take precedence.
- **AC-AGENTS-RICH-OUTPUT-FILES-003.4:** A path or link that leaves the artifacts
  folder shall not be read through this prefix. Without an artifacts folder, the
  path shall be an ordinary workspace path.
- **AC-AGENTS-RICH-OUTPUT-FILES-003.5:** In a single-repository task, saving an
  opened artifact shall fail with an error and shall not create or change a file in
  the checkout.
- **AC-AGENTS-RICH-OUTPUT-FILES-003.6:** Tool discovery, the agent instructions and
  the authoring guide shall state where paths start and how to refer to the
  artifacts folder. When a missing file is reported and the task has an artifacts
  folder, the error shall also name this option.

## Out of scope

Repair of cards that already exist, a file picker in the card, Markdown file links,
and other files beside the checkout. Archive removes the artifacts folder, so a card
that uses it then shows the missing-file message of 001.6.
