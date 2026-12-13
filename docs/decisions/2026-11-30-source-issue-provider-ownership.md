# ADR-2026-11-30-source-issue-provider-ownership: Source-issue provider ownership

**Status:** proposed
**Date:** 2026-11-30
**Area:** protocol

## Context

Jira and Linear write-back already uses exact Host commands, scoped approvals,
and durable receipts. Other trackers need to participate in the same commands
when a task comes from a plugin. [GitHub issue #5611](https://github.com/kdlbs/kandev/issues/5611)

## Decision

The Host binds each plugin-supplied task link to a provider ID and the owning
installation. The Host controls approval, versions, send reservation, and
receipts. The provider owns tracker credentials, state, and transport.

The first link is immutable for that task. An in-place upgrade retains the
installation identity. A replacement installation can create links on other
tasks. Existing native links stay in the Jira and Linear stores.

Use typed provider callbacks with a bounded lifetime. Reserve external sends
under the approval gate. Run the callback outside that gate and retain the
reservation across restart. A worklog with an unknown tracker outcome remains
uncertain under its original key.

## Consequences

Consumers use the same receipt and conflict model for each provider. Plugin
ownership changes cannot redirect an existing link to a different installation.
The Host needs one durable association table and an additive SDK contract. A
tracker without reliable reconciliation can leave a worklog outcome uncertain.

## Alternatives considered

- Plugin-specific actions let each plugin ship independently. Each consumer needs tracker-specific integration, approval, and retry handling.
- Task metadata offers a convenient link field. Generic metadata writers can change it, so it cannot establish ownership for Host write-back.
- Provider IDs alone simplify lookup. Reassigning an ID can route historical task writes to a new installation.

The [source-issue write-back design](../specs/plugins/system-design/source-issue-writeback.md)
defines the contract that implements this decision.
