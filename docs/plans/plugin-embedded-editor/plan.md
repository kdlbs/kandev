---
created: 2026-12-06
status: done
requirements:
  - REQ-EXECUTORS-PLUGIN-002
system_design:
  - ../../specs/executors/system-design/remote-executor-plugins.md
legacy_specs: []
---

# Embedded editor on plugin executors

## Overview

Remote plugin sessions never offered **VS Code (Embedded)**. The editor
capability resolver had no answer for `plugin_remote`, so it returned false
even when the provider declared the embedded editor capability and the launched
environment kept it.

## Scope

- Resolve embedded VS Code support for a plugin session from the effective
  capabilities recorded on its running executor record at launch.
- Use that decision in the task-session status capability and in the
  open-editor service.

## Exclusions

- Changes to built-in executor decisions.
- Changes to the plugin manifest, protocol, or capability negotiation.
- Frontend changes. The frontend already follows `embedded_vscode`.

## Approach

Add a session-aware resolver beside the existing executor-type resolver. For
`plugin_remote` it reads the `plugin_executor` inventory stored on the running
executor record and returns its `embedded_editor` flag. A missing record, a
record from another runtime, or unreadable metadata resolves to false. Every
other executor type keeps the existing rule.

The [remote executor plugins requirements](../../specs/executors/requirements/remote-executor-plugins.md)
define acceptance criterion 002.9. The
[remote executor plugins design](../../specs/executors/system-design/remote-executor-plugins.md#effective-capabilities-and-expiry)
defines effective capabilities and the rule that a missing optional capability is false.

## Work order

- [x] [Task 01 – Resolve embedded VS Code from the plugin launch record](task-01-resolve-plugin-embedded-editor.md)

## Risks

A session launched before its running record exists reports the embedded
editor as unavailable until the record is written. That matches the existing
fail-closed rule for unresolved executors.
