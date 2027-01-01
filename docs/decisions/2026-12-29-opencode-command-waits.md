# ADR-2026-12-29-opencode-command-waits: Native shell evidence for command waits

**Status:** accepted
**Date:** 2026-12-29
**Area:** protocol

## Context

A foreground shell may detach on timeout. ACP reports a running result,
but cannot establish continued activity or consumption of a shell notice.
Multiple shell results can reach one execution. Old results persist in context.

## Decision

Extend the shell outcome boundary of [the plugin decision](2026-10-28-opencode-integration-plugin.md)
only for [qualified command waits](../specs/disambiguate-waiting/system-design/command-wait.md).
Require an ACP 1 claim, creation and a native idle snapshot for live status.
The serialized root runner promotes synthetic notices. Exact delivery of
the bound inbox item establishes consumption, independent of which prompt
started that execution. A successful response is a separate fact.

## Consequences

The managed packaged test must exercise both automatic and shared manual
delivery on pin changes. Missing native support keeps legacy behavior.
This does not authorize transcript reconstruction or automatic prompts.
