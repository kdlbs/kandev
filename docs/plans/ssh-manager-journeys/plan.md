---
created: 2026-11-30
status: proposed
requirements:
  - REQ-EXECUTORS-SSH-CONNECTIONS-004
system_design:
  - ../../specs/executors/system-design/ssh-connection-management-ui.md
legacy_specs: []
---

# Verify and improve SSH manager journeys

The [usage guide](../../public/ssh-connection-manager.md) describes the current build. The design below addresses the reported friction. Update the guide with verified labels after implementation.

1. [Bastion setup and return](task-01-bastion-continuation.md).
2. [Identity details and removal](task-02-identity-details.md).
3. [Cross-journey browser and live SSH coverage](task-03-journey-verification.md).

Desktop and phone use the same headings and flow. Phone puts actions on their own lines and uses the existing touch picker.

    New bastion
    For Build destination
    Name / Host / Port / Remote account / Identity
    Back to destination                         Save changes

    Build relay                         SSH verified
    For Build destination                         Use bastion

    Deployment key                      Managed key
    Fingerprint                         SHA256:…
    Public key                    Show | Copy public key

    Used by
    Connections                         Build server ›
    Executors                           Nightly build ›
    Sessions                            Build task ›
    Resolve these references to enable Delete.
