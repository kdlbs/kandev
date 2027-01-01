# ADR-2026-12-15-remote-journal-ownership: Bind remote journals to verified retained storage

**Status:** accepted
**Date:** 2026-12-15
**Area:** protocol

## Context

A surviving workspace does not establish that the agent's output survived. A remote Docker daemon cannot mount controller-local storage. Plugins own their own resource lifetimes. Container names and a writable path alone cannot establish continuity.

## Decision

Give each newly provisioned remote Docker container a separate daemon-local journal volume. Sessions that reuse the same verified container share that volume and keep separate owner directories. Persist each binding before dispatch. Replacements use a container name derived from the verified volume so that concurrent replacements cannot mount it into separate containers. Verify the retained mount and volume before starting a stopped container. Existing container-local owners keep their original binding.

Plugins opt in through an additive, versioned resource descriptor that identifies the retained resource, private journal root and lifetime. Verify resource ownership and negotiated agentctl capability before promising replay. Missing support allows limited recovery on new sessions. A missing previously required binding blocks unsafe admission.

## Consequences

The [continuity design](../specs/platform/system-design/remote-executor-continuity.md) governs verification and retirement. Providers must track and clean owned volumes, isolate journal contents and support compatibility checks. A controller downgrade must respect existing bindings. Workspace retention remains independent.

## Alternatives Considered

Container-local storage loses the journal on replacement. Copying it to the controller cannot protect output produced while disconnected. Assuming every plugin retains its workspace would promise replay on ephemeral resources. Requiring a new capability from all plugins would break older providers.
