---
status: draft
system: plugins
created: 2026-12-26
owners:
  - kandev
---

# Task Files providers

## Overview

A user can replace the browser inside Files while continuing work in the
same task. Plugins owns eligibility and recovery. The host retains authority
over files, navigation, permissions and the running session.

## Terminology

A provider presents the full browser. Native is the built-in offline default.
A scope identifies the current actor, workspace, task, session and executor roots.
A generation is one load of a provider.

## Requirements

### REQ-PLUGINS-FILES-001: Scoped browsing

#### Acceptance criteria

- **AC-PLUGINS-FILES-001.1:** A provider shall observe only authorized roots,
  ordered lazy children, search results and interaction state. Bounded pages
  shall preserve one ordered result revision across page publication, loading,
  scrolling, focus and selection changes. Closing search or cancelling one
  read shall leave other current readers usable.
- **AC-PLUGINS-FILES-001.2:** On a gap or reconnect the browser shall recover
  from current authorized data. Scope changes and revocation shall immediately
  hide invalid rows. Late replies, duplicates and obsolete cursors shall never
  change current results, even on return to the same task. When membership,
  identity, order or query changes invalidate continuation, the browser shall
  discard affected pages and restart the current authorized request from
  the first page without mixing revisions.

### REQ-PLUGINS-FILES-002: Host actions

#### Acceptance criteria

- **AC-PLUGINS-FILES-002.1:** Both providers shall support native focus,
  keyboard and range selection, expansion, reveal, opening, editor navigation,
  path copy, Chat context, download and source actions under the same permissions.
  Denied actions shall have no effect.
- **AC-PLUGINS-FILES-002.2:** Create, rename, move, delete and upload shall
  respect current grants, target identity, revision and host confirmations.
  Cancelled, escaped, stale or revoked requests shall leave disk unchanged.
  Partial results shall identify each item's outcome.
- **AC-PLUGINS-FILES-002.3:** After a lost reply or replacement a user shall
  see the original operation's outcome or an explicit unknown state. Accepted
  effects shall reconcile in their original scope without duplicate execution,
  automatic retry or loss of dirty editor content.

### REQ-PLUGINS-FILES-003: Personal replacement

#### Acceptance criteria

- **AC-PLUGINS-FILES-003.1:** Native shall remain unchanged offline and until
  explicit selection. Install, enable and preview shall leave the saved choice
  alone. Show attributed, enabled, compatible and approved views in stable
  order. Remember a unique choice per account and workspace across reloads.
- **AC-PLUGINS-FILES-003.2:** Failed updates shall preserve the authorized
  working generation. On crash, ambiguous or missing choice, incompatible
  version, disable, uninstall or revoked access, show native with accessible
  recovery. Restore default shall clear only this choice. Users shall be able
  to start without executing contributed UI and retry or roll back explicitly.
- **AC-PLUGINS-FILES-003.3:** Switching, upgrading and restoring during a turn
  shall preserve layout, task, diff, dirty tabs, selection, scroll, focus,
  draft and transfers within scope. Repeated swaps shall leave no retired
  listeners, active grants or additional agent, backend or executor starts.

### REQ-PLUGINS-FILES-004: Independent providers

#### Acceptance criteria

- **AC-PLUGINS-FILES-004.1:** An author shall independently build, test and
  package official source and a blank-project alternative against the same
  public SDK. Both shall run on the same compatible host. Older hosts shall
  retain native behavior. Failed rebuild and rollback shall preserve fork edits.
- **AC-PLUGINS-FILES-004.2:** Desktop, tablet and phone shall keep panel identity,
  saved navigation, archived and absent-session states, accessible actions,
  bounded rendering and natural order across local, remote and multiple roots.
  Official shall match native. Custom shall add redundant repository color cues
  and denser desktop rows while retaining labels, touch sizes and operations.

## Out of scope

File viewer replacement, automatic activation, source editing infrastructure,
untrusted code isolation, marketplace changes and native removal.

## Implementation plan

[Files providers](../../../plans/files-providers/plan.md)
