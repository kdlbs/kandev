---
status: draft
system: platform
created: 2026-12-29
owners:
  - kandev
---

# Session resources and Task Manager

## Overview

A developer waiting for a build needs to see whether it is doing work, which command is responsible and where it runs. Platform owns cross-executor observations. [Remote session metrics](remote-session-metrics.md) governs machine selection. A session reading covers attributed work only. An executor reading describes its visible machine or container.

## Requirements

### REQ-PLATFORM-RESOURCES-001: Scoped usage

**Intent:** Distinguish work by execution even when tasks share a machine.

#### Acceptance criteria

- **AC-PLATFORM-RESOURCES-001.1:** A session shall count its agent, foreground commands and attributable background descendants once each. Show CPU in cores, resident memory and separate disk read and write rates where supported. Show a safe executable name in summaries. While the details are open, show each process command line with likely secrets masked before it leaves the execution environment. Only enable output for an authorized, current workload with output. Identify incomplete attribution and distinguish unavailable from measured zero.
- **AC-PLATFORM-RESOURCES-001.2:** Only authorized viewers shall receive task and process details. Switching sessions, losing access, disconnection, ambiguous identity or loss of scoped collection permission shall clear affected readings immediately on detection. Restore only fresh matching readings. Never substitute host data.
- **AC-PLATFORM-RESOURCES-001.3:** Concurrent viewers shall share sampling. Closing one view shall preserve other viewers' updates. The last release shall return sampling to the background rate without starting or stopping any workload.
- **AC-PLATFORM-RESOURCES-001.4:** While Kandev runs it shall collect the host, and every running session as AC-PLATFORM-RESOURCES-001.6 allows, at the configured frequency, local and remote, whether or not anyone is viewing. Hovering, keyboard focus or opening details for a session or the machine, and an open Task Manager, shall temporarily raise the frequency for what they show and restore it when they close or the tab is hidden. Visibility preferences change only what a user sees.
- **AC-PLATFORM-RESOURCES-001.6:** Each user shall have a Measure all running sessions setting, on by default. On, the running sessions that user can access are collected at the configured frequency. Off, a session is collected for that user only while its task is focused or a view inspects it, and history has gaps elsewhere. A session stays collected in the background while any user with access has the setting on. The host is not affected.
- **AC-PLATFORM-RESOURCES-001.5:** Opening Tasks shall raise the frequency for accessible running sessions on the visible page. Processes and Performance shall replace that with the selected session or machine. Closing shall restore the previous frequency without changing saved settings. Disabled remote status readings shall remain disabled throughout.

### REQ-PLATFORM-RESOURCES-002: Recent activity

**Intent:** Make trends available on demand with predictable cost.

#### Acceptance criteria

- **AC-PLATFORM-RESOURCES-002.1:** History shall cover the last 15 minutes. Show gaps across interruptions, clear the browser copy on account change and never request history on hover. Discard older inactive sources when the cache is full.
- **AC-PLATFORM-RESOURCES-002.2:** A reload, reconnect or newly opened browser shall show the retained history of the host and of each authorized session, with a gap where nothing was sampled. Only numeric readings shall be retained, in backend memory, never commands, paths or process names. A backend restart starts history empty. Deleting a session shall discard its history.
- **AC-PLATFORM-RESOURCES-002.3:** A newly opened view of the host or of a session that has been running shall already have a trend. Command lines shall be read only while details are open.

### REQ-PLATFORM-RESOURCES-003: Focused session visibility

**Intent:** Save space when quiet while revealing pressure from a busy build or a memory-heavy idle process.

#### Acceptance criteria

- **AC-PLATFORM-RESOURCES-003.1:** Appearance shall retain Always, When busy or Never per user across reloads independently of host display. Always shall reserve the live session control even while waiting. Never shall remove its space. It does not change whether sessions are collected in the background.
- **AC-PLATFORM-RESOURCES-003.2:** When busy shall reveal borderless labels followed by small rings and, except on phones, percentages next to background jobs on qualifying CPU, memory or disk activity, even without background jobs. Idle agent processes, configured MCP servers and their descendants shall not reveal the meters from memory alone, even under pressure. Include their usage in displayed totals and reveal qualifying CPU or disk activity from them. Quiet work shall leave no empty gap after cooldown. Job controls shall remain independent.
- **AC-PLATFORM-RESOURCES-003.4:** Each user shall be able to set the CPU, memory and disk letters in Custom, up to six characters, for the top bar, status bar and session meters. An empty label shows only the ring. Labels shall persist across reloads, and Standard shall keep saved custom letters.
- **AC-PLATFORM-RESOURCES-003.5:** Each user shall choose what appears beside each value (letters, icons or nothing), whether rings are drawn, and whether percentages are shown, through Minimal, Standard, Numbers or Custom. The selected preset shall be derived from saved values, any other combination shall be Custom, and choosing Custom without changing values shall keep it expanded. Custom shall keep at least one of Ring and Percentage on. The choice applies to session meters, the top bar, status bar and phone Status drawer. Readings without a ring (no capacity, temperature, system load) shall keep their numbers, accessible labels shall keep the value, and hiding percentages shall expose the name and value on hover without opening details.
- **AC-PLATFORM-RESOURCES-003.6:** Each user shall choose whether session details and machine readings open on click (default) or also on hover. Keyboard activation and touch work in both modes. Opening by either way counts as opening the details. With hover enabled, hover shall show machine details, while clicking or activating machine readings on the top bar or status bar shall open the Task Manager Tasks view and close the details popover without flashing it behind the dialog; touch shall keep toggling the popover, and closing the Task Manager shall return focus to the trigger without reopening the popover. With hover disabled, pointer hover shall not open the machine popover; click or keyboard shall open it and click mode shall stay unchanged.
- **AC-PLATFORM-RESOURCES-003.7:** While configuring resource display, settings shall show a live sample on each preset row that reflects unsaved choices, including letters, rings, percentages and icons, and shall expand Custom controls in place instead of a separate preview block. Behaviour and Advanced sections shall group session meter visibility, hover details, computer usage, personal background measurement and instance-wide sampling controls.
- **AC-PLATFORM-RESOURCES-003.3:** Opening the details shall expose session trends, values, units, read/write rates and busiest known commands. Command rows shall show the program and its arguments as AC-PLATFORM-RESOURCES-004.3 describes. Touch shall offer equivalent details. Activation shall lead to that session's processes. Background jobs shall offer Resources when the meters are hidden.

### REQ-PLATFORM-RESOURCES-004: Native resource inspection

**Intent:** Identify resource consumers across local and remote tasks without installing a plugin.

#### Acceptance criteria

- **AC-PLATFORM-RESOURCES-004.1:** Top bar and status surfaces shall preserve source, visibility, ordering and density preferences. Hover or focus shall reveal freshness, trends, available capacity, storage and activity. Turning off execution environment collection shall clear remote machine readings on status surfaces while preserving authorized focused session and dialog readings. Appearance shall identify the status bar, task environment panel and plugins as consumers of remote machine readings and explain that session meters and Task Manager work separately. Activation shall open one native Tasks view. Phone shall offer equivalent access from Status.
- **AC-PLATFORM-RESOURCES-004.2:** Tasks shall list accessible tasks together, identify executors, sort by usage, hide or restore idle work, expand sessions and commands and allow opening a task. Keep search collapsed behind a search button that filters listed tasks by title, executor and command, and keep the Tasks footer and controls unchanged. Keep a global environment selector absent. Processes and Performance shall place a searchable session picker at the right of the tab row with task title, executor label and session name, plus CPU cores and RAM when known, without an empty option. The picker shall work with keyboard and touch, close on Escape without closing the dialog, and span a full-width line under the tabs with 44-pixel targets on phones. The native shortcut shall coexist with existing plugin installations without duplicate actions. A conflicting effective native shortcut shall win. Distinct remaps shall open their respective actions.
- **AC-PLATFORM-RESOURCES-004.3:** Processes shall follow the chosen session with its process tree, PID, rates, elapsed time and available output. Show the program first, named by the executable's file name, with arguments dimmed. Shorten an absolute or home path argument of more than two segments to an ellipsis and its last two segments, leave URLs unchanged, and keep the full command in the title. Order top-level processes and the children of each parent by the CPU used by each process and its descendants, highest first, then by their memory, then by PID. Hide the Output column when no row has output. Its footer shall show the selected session's process count, CPU of capacity, RAM of limit and an Open task action. Performance shall place one segmented 1, 5 or 15 minute range control left of the picker, remove the repeated task title header, and show full-width stacked CPU, RAM and Disk cards with of N cores and of N GB limits when known, gridlines, and N min ago and now labels; read and write rates shall both sit inside the Disk card, and the cards shall fit the dialog without scrolling at 1440x900. Require a session choice for mixed executors. Show waiting until counters have a baseline. Explain unavailable sources, link disabled status collection to Appearance when permitted and recover in place.
- **AC-PLATFORM-RESOURCES-004.4:** Keyboard and touch users shall reach every view and return to the opener. When access changes or a session disappears during a Tasks refresh, recover the remaining authorized rows automatically. If recovery fails, offer manual retry without identifying the denied session. Empty, loading and offline states shall stay navigable on desktop, tablet and phone without page overflow.

## Out of scope

Arbitrary process termination, unrelated machine process lists, history older than 15 minutes, long-term reporting, changing plugin installations and provider billing.
