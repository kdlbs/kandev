# ADR-2026-12-04-personal-plugin-settings: Explicit personal plugin settings

**Status:** proposed
**Date:** 2026-12-04
**Area:** frontend

## Context

The standard plugin detail mounts `plugin-settings` only for administrators. Voice Mode uses that contribution for preferences that its storage API already scopes to the signed-in user. Plugin authors also use the slot for installation controls. The host cannot infer which kind of control a component contains.

## Decision

Use a distinct `plugin-personal-settings` contribution on the standard detail. Authors opt in through the existing owner-scoped component registry. Keep the `plugin-settings` contribution and configuration actions under their existing authorization. Server authorization remains the authority for reads and mutations.

## Consequences

Members can receive controls intended for their own preferences. Existing plugin settings keep their current audience. Authors can feature-detect the new host rendering surface and use their existing contribution on older hosts. The shared detail keeps the same shortcut editor and installation management.

## Alternatives considered

Opening `plugin-settings` to every viewer would display existing admin workflows to members. Replacing the whole settings route gives the plugin control of the page and requires it to recreate the common detail interactions. The explicit contribution preserves a shared page and makes the author's intent visible at registration.

The [plugin settings design](../specs/plugins/system-design/plugin-settings-experience.md) describes the host and author contracts.
