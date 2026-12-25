---
status: active
system: plugins
created: 2026-12-25
owners:
  - kandev
---

# Replaceable Changes views

## Overview

A developer reviewing an agent's work can switch how Changes presents working
files without leaving the task. An author can distribute a view from a separate
repository through the normal plugin package lifecycle. Plugins owns the choice
of renderer and its public contract. Git and session operations stay with Kandev.

## Requirements

### REQ-PLUGINS-CHANGES-VIEWS-001: Working file presentation

The default is the installed product's existing presentation. A custom view
arranges visible files into named groups within each repository and staging
section. History and pull request comparisons remain independent.

#### Acceptance criteria

- **AC-PLUGINS-CHANGES-VIEWS-001.1:** An author shall be able to supply a named,
  versioned working-file view using only public contracts. Existing plugins
  shall continue to work. A conflicting or incompatible registration shall
  never displace a working provider, including during a failed update.
- **AC-PLUGINS-CHANGES-VIEWS-001.2:** With no alternatives or saved choice,
  users shall retain the existing panel, flat or tree setting, file actions,
  search, history, archived behavior and saved layout. Installing alternatives
  shall leave the default selected until the user chooses one.
- **AC-PLUGINS-CHANGES-VIEWS-001.3:** A selected view shall show each matching
  working file exactly once per repository and staging section, update with
  Git and filtering, and retain correct diff, range selection and bulk action
  targets even for equal paths in different repositories or change layers.
- **AC-PLUGINS-CHANGES-VIEWS-001.4:** Desktop keyboard and phone touch users
  shall be able to choose a view, identify its owner, reload into that choice
  in this browser for the same person and workspace, and restore the default.
  Other users, workspaces and the existing layout setting shall be unaffected.
- **AC-PLUGINS-CHANGES-VIEWS-001.5:** During a view switch, compatible live
  replacement or restore, an open diff, still-valid selection, filter,
  panel placement and running session shall survive. The next Git update and
  agent output shall reach the same task without a page reload or new run.
- **AC-PLUGINS-CHANGES-VIEWS-001.6:** For an unavailable, ambiguous, throwing
  or invalid selected view, the user shall see the official file list, a
  recoverable status and a way to restore default. Loading shall preserve
  the saved choice. No other plugin shall be selected automatically. A failed
  preference write shall be visible and leave the panel usable.

## Out of scope

Editing or executing new source, sharing live state, changing permissions,
cross-device preferences, replacing Git controls, arbitrary whole-panel UI,
application installation and production plugin publication are separate work.
