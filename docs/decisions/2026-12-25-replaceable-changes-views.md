# ADR-2026-12-25-replaceable-changes-views: Replace a presentation inside an existing panel

**Status:** accepted
**Date:** 2026-12-25
**Area:** frontend, protocol

## Context

[Issue 6215](https://github.com/kdlbs/kandev/issues/6215) calls for both
customizable official bases and independently authored applications distributed
from their owners' repositories. The first experiment must distinguish a
replacement from adding another panel. Changes combines virtualized file rows,
history, responsive controls and actions that can discard work. Duplicating
that machinery would make a small grouping change expensive to maintain.

## Decision

Give the working file presentation a stable identity within Changes. Use the
existing plugin lifecycle and a typed, synchronous view description. Both
the bundled default and an independently packaged view implement the same
public presentation contract. The shell selects one explicitly and retains
the original implementation offline. Kandev owns file identity, navigation,
selection and all mutations. Keep the choice separate from package enablement.

An author can start from an official example or write a provider from scratch
against the standalone SDK. Production sources stay in the author's repository.
An installed, operator-enabled package supplies code. A saved preference
identifies a contribution and can never install, fetch or authorize a package.
Existing [canvas distribution](../public/canvases.md#share-and-install-a-canvas)
remains available for standalone applications. Composing those applications,
workflows and providers into a portable base needs a separate design.

## Consequences

The default and grouped views share keyboard handling, virtualization and
Git semantics. A group renderer cannot invent file actions. Native plugin
JavaScript is still trusted and executes in the host. A future authoring
preview needs its own trust decision. Revisit the contract after measuring
the experiment and before extracting another surface. This decision does
not freeze an application format or require a new runtime.

## Alternatives Considered

- A second task panel already works for additive tools, but would create a
  separate layout identity and leave the original Changes implementation private.
- A whole-panel React replacement offers more freedom but forces authors to
  reconstruct filtering, history and recovery before they can group files.
- A built-in grouping flag would be cheaper for one grouping, but would give
  independent authors no way to supply a new one.
