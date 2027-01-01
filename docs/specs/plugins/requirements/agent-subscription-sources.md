---
status: draft
system: plugins
created: 2026-12-24
owners:
  - kandev
---

# Plugin Agent Subscription Sources Requirements

## Overview

Delivery status: plugin subscription sources are a planned capability and are
not shipped in PR 6188. The implementation work remains pending.

A plugin can contribute its own subscription sources: kinds of things that
agents can watch, with events the plugin defines. Examples are a deployment
that succeeds or fails, a Bitbucket pull request whose build finishes, or a
ticket that changes status. Agents subscribe to a plugin target with the same
MCP tools they use for sessions, tasks and change requests, and receive wakes
through the same delivery.

The plugin system owns this capability because its durable contract is a
plugin contribution point: a manifest declaration, a protocol and a
capability. Subscriptions, wake delivery, fencing and the Subscriptions panel
stay owned by the task system's
[agent subscriptions](../../tasks/requirements/agent-subscriptions.md), and
every rule there applies to plugin targets unless this document says
otherwise.

The plugin reports what happened. Kandev decides who is woken, when, and with
which text. A plugin cannot create, move or remove subscriptions, choose a
recipient, or learn which sessions subscribed.

Unavailability has two outcomes:

- A disabled, crashed or unapproved plugin keeps its subscriptions active
  without wakes. The panel shows the source as unavailable, and wakes resume
  with the next report after it recovers.
- An uninstalled plugin, or an upgrade that removes a source, ends its
  subscriptions with a final notice.

## Implementation Plans

- [Agent subscriptions](../../../plans/agent-subscriptions/plan.md).

## Terminology

- **Subscription source:** A kind of target declared by a plugin, with its
  events, terminal events and target reference fields.
- **Target reference:** The fields an agent passes to identify one target of a
  source, such as `{env: "prod", service: "api"}`.
- **Target key:** The canonical identity the plugin returns for a target
  reference. Two references with the same key are the same target.
- **Occurrence key:** A plugin-chosen identity for one happening of an event on
  a target, such as a deployment ID. Kandev wakes once per new key.
- **Available:** A source whose plugin is enabled and running, implements the
  source protocol, and has the source capability approved in the workspace.

## Requirements

### REQ-PLUGINS-SUBSCRIPTION-SOURCES-001: Declare subscription sources

**Intent:** Plugin authors can add watchable kinds without core changes.

#### Acceptance criteria

- **AC-PLUGINS-SUBSCRIPTION-SOURCES-001.1:** A plugin manifest shall be able
  to declare up to 16 subscription sources. Each has a unique key, a label, a
  description, 1 to 16 events, up to 8 terminal events and a target reference
  schema in the bounded schema dialect used by automation conditions. Event
  names shall be unique within the source and distinct from terminal event
  names. The system shall reject an invalid declaration at install with an
  error naming the source.
- **AC-PLUGINS-SUBSCRIPTION-SOURCES-001.2:** A manifest declaring subscription
  sources shall require a managed binary runtime and the
  `agent_subscription_sources` write capability. A plugin that does not
  implement the source protocol shall load normally with its sources
  unavailable.
- **AC-PLUGINS-SUBSCRIPTION-SOURCES-001.3:** A source shall be available in a
  workspace only while its plugin is enabled and running and a workspace
  manager has approved the `agent_subscription_sources` capability for that
  workspace.

### REQ-PLUGINS-SUBSCRIPTION-SOURCES-002: Discover and subscribe through MCP

**Intent:** Agents find plugin sources and subscribe to them like built-in
targets.

#### Acceptance criteria

- **AC-PLUGINS-SUBSCRIPTION-SOURCES-002.1:** When a session calls
  `list_subscriptions_kandev` and asks for sources, the system shall also
  return every plugin source available in the caller's workspace, with its
  target form, label, description, events, terminal events and target
  reference fields, listing at most 50 and marking the list truncated beyond
  that. Unavailable sources shall not be listed. No separate source-listing
  tool shall be added.
- **AC-PLUGINS-SUBSCRIPTION-SOURCES-002.2:** When a session calls
  `subscribe_kandev` with a plugin source, a valid target reference and
  declared events, the system shall ask the plugin to describe the target. If
  the plugin accepts it, the system shall create the subscription with the
  plugin's target label and return the target's current state. Ownership,
  re-subscribe and the 20-subscription limit shall apply as for built-in
  targets.
- **AC-PLUGINS-SUBSCRIPTION-SOURCES-002.3:** The system shall reject a plugin
  subscription, creating nothing, when the source is unknown or unavailable,
  an event is not declared by the source, the reference fails the schema, the
  plugin reports the target as not found, forbidden or already ended, or the
  plugin does not answer within 5 seconds. The error shall carry the stable
  code for the reason, and only a timeout or transport failure shall be
  retryable.
- **AC-PLUGINS-SUBSCRIPTION-SOURCES-002.4:** Occurrences the plugin reports as
  already current when the subscription is created shall be recorded as its
  baseline and shall not produce wakes.

### REQ-PLUGINS-SUBSCRIPTION-SOURCES-003: Report events

**Intent:** Plugins turn provider changes into wakes without owning delivery.

#### Acceptance criteria

- **AC-PLUGINS-SUBSCRIPTION-SOURCES-003.1:** When a plugin reports an event
  with a target key, occurrence key and summary, every active subscription in
  that workspace on that target that chose the event shall receive one wake
  through the agent subscription delivery, with the same queueing, coalescing
  and fencing as built-in events.
- **AC-PLUGINS-SUBSCRIPTION-SOURCES-003.2:** A report repeating the last
  occurrence key for that subscription and event shall produce no wake. A
  retried report with the same request identity shall return the original
  result.
- **AC-PLUGINS-SUBSCRIPTION-SOURCES-003.3:** When a plugin reports a terminal
  event, every active subscription on the target shall receive a final notice,
  whatever events it chose, and shall end with reason `target_ended`.
- **AC-PLUGINS-SUBSCRIPTION-SOURCES-003.4:** The wake text shall be formatted
  by Kandev. It shall name the plugin, source, target label and event, and
  show the plugin summary as quoted plugin-reported text, at most 300
  characters, with control characters and newlines removed. A report shall not be able to
  select a recipient, task or session.
- **AC-PLUGINS-SUBSCRIPTION-SOURCES-003.5:** The system shall reject a report,
  with no effect, when the source is unavailable in that workspace, the event
  is not declared, or the target has no active subscription. It shall return
  a rate-limited result after 120 reports per minute from one plugin in one
  workspace.
- **AC-PLUGINS-SUBSCRIPTION-SOURCES-003.6:** A plugin shall be able to list
  the active targets of its own sources in a workspace, with target key,
  target reference and the union of subscribed events, and without any
  subscriber task or session identity.

### REQ-PLUGINS-SUBSCRIPTION-SOURCES-004: Lifecycle and recovery

**Intent:** Plugin restarts, outages and removal never lose or fake events.

#### Acceptance criteria

- **AC-PLUGINS-SUBSCRIPTION-SOURCES-004.1:** After a backend restart, a plugin
  becoming active again, or the capability being approved again, the system
  shall ask the plugin for the current state of each active target of its
  sources. New occurrences shall produce wakes, and targets reported as ended
  shall deliver the final notice.
- **AC-PLUGINS-SUBSCRIPTION-SOURCES-004.2:** While a source is unavailable,
  its subscriptions shall stay active, produce no wakes, and be shown as
  unavailable in the Subscriptions panel. Users shall still be able to remove
  them.
- **AC-PLUGINS-SUBSCRIPTION-SOURCES-004.3:** When a plugin is uninstalled, or
  an upgrade removes a source, its active subscriptions shall receive a final
  notice and end with reason `source_removed`. When an upgrade removes some
  events of a source, subscriptions shall drop those events and end with
  `source_removed` only when none remain.

### REQ-PLUGINS-SUBSCRIPTION-SOURCES-005: Panel presentation

**Intent:** Users can tell plugin watches apart and see when a source is
unavailable.

#### Acceptance criteria

- **AC-PLUGINS-SUBSCRIPTION-SOURCES-005.1:** Subscriptions panel rows for
  plugin targets shall show the plugin name, source label, target label,
  events, last wake and last report time on desktop and phone. Source and
  event labels shall use the plugin's registered translation for their
  declared key in the current locale, and the manifest label otherwise. The
  plugin name and target label are plugin data and shall render untranslated
  as plain text.
- **AC-PLUGINS-SUBSCRIPTION-SOURCES-005.2:** A row whose source is unavailable
  shall show a localized unavailable badge naming the plugin. History rows
  shall show the `source_removed` reason in every supported locale.

## Out of scope

- Plugins adding events to built-in session, task or change-request targets.
- Plugins creating, changing or removing subscriptions, or choosing
  recipients.
- Subscription sources from plugins without a managed binary runtime,
  including web-app-only plugins.
- Plugin targets shared across workspaces.
- User-configurable report rate limits.
