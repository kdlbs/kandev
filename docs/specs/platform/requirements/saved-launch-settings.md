---
status: draft
system: platform
created: 2026-12-25
owners:
  - kandev
---

# Saved launch settings requirements

## Overview

Kandev saves the model, mode and agent options of a task or session and replays
them at start, resume and context reset. Agents change often, so a saved option
value can disappear. The session must keep working, and the saved value must not
cause a failure later. [Issue #6180](https://github.com/kdlbs/kandev/issues/6180)

## Terms

- **Launch settings record:** a saved copy of model, mode and agent options that
  Kandev can replay.
- **Explicit choice:** an option value from a user, a workflow rule, or the
  settings a task inherited when it was created.
- **Unavailable value:** a value missing from the choices that the connected
  agent verifiably offers for that option and the active model, after the
  equivalent-value rules apply.

## Requirements

### REQ-PLATFORM-SAVED-LAUNCH-SETTINGS-001: Versioned records

**Intent:** A later Kandev version can tell which format a saved record uses.

#### Acceptance criteria

- **AC-PLATFORM-SAVED-LAUNCH-SETTINGS-001.1:** Every launch settings record that Kandev writes shall carry its format version, including settings inherited through MCP `create_task`.
- **AC-PLATFORM-SAVED-LAUNCH-SETTINGS-001.2:** A record without a version shall be read as legacy format 0 with the same model, mode and options. Reading shall not rewrite saved data. The next change to that record shall save the current format.
- **AC-PLATFORM-SAVED-LAUNCH-SETTINGS-001.3:** Format 1 shall remain readable by Kandev releases that predate versioning, with the same model, mode and options.
- **AC-PLATFORM-SAVED-LAUNCH-SETTINGS-001.4:** Automated checks shall fail when the record format changes without a new version, a migration and a frozen sample. Every earlier sample shall still load with its expected settings.
- **AC-PLATFORM-SAVED-LAUNCH-SETTINGS-001.5:** When a record uses a newer or invalid version, Kandev shall use the model, mode and options that it recognizes. The session shall remain usable.

### REQ-PLATFORM-SAVED-LAUNCH-SETTINGS-002: Unavailable values do not interrupt work

**Intent:** A session continues when an agent update or model change removes a saved value.

#### Acceptance criteria

- **AC-PLATFORM-SAVED-LAUNCH-SETTINGS-002.1:** On start, resume and context reset, Kandev shall skip an unavailable value and continue with the agent's current value. The first prompt shall be sent as usual, without a user action.
- **AC-PLATFORM-SAVED-LAUNCH-SETTINGS-002.2:** When an explicit choice is unavailable, Kandev shall remove it from the session's saved settings, so that it is not replayed. A newer choice made in the meantime shall be kept. A report from an older model or settings generation shall not remove or report a saved choice when the current model settings still offer its value or do not uniquely confirm that it is unavailable. The report may remove and report the choice when the current model settings uniquely identify the option and confirm that the value is unavailable, and the saved value still matches the reported value. Agent profiles shall not change.
- **AC-PLATFORM-SAVED-LAUNCH-SETTINGS-002.3:** Task chat shall show one muted, localized line for the removed choices, with each option, its old value and the current value when known. It shall not show an error or require an action. A failed transcript write shall leave enough durable notice data for a retry, and retries shall not create a duplicate after the saved value has been removed.
- **AC-PLATFORM-SAVED-LAUNCH-SETTINGS-002.4:** Kandev shall keep a saved choice when the option or its choices are missing, partial or ambiguous, when the requested model was not applied exactly, or while a recovery restores the provider's own settings.
- **AC-PLATFORM-SAVED-LAUNCH-SETTINGS-002.5:** An agent version change alone shall have no effect on saved settings and shall show no message.

## Scope

Model selection, permission modes and Pi thinking levels keep their own rules. A
permission mode that cannot be confirmed still stops the launch. A value that the
agent offers and then refuses keeps its existing behavior.

## Related contracts

- [Session config reconciliation](session-config-cross-agent-reconcile.md) owns
  option filtering and equivalent values.

## System design

- [Saved launch settings](../system-design/saved-launch-settings.md)
