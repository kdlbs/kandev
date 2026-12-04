---
created: 2026-11-30
status: implemented
requirements:
  - REQ-EXECUTORS-SSH-CONNECTIONS-004
system_design:
  - ../../specs/executors/system-design/ssh-connection-management-ui.md
legacy_specs: []
---

# Focus the key installation journey

The supplied desktop screenshot shows an open installation form beside a disabled setup check, above a disabled host details action. Three headings introduce one method choice, and the footer offers Review installation before the user can use it.

Keep the connection as the return destination and move optional installation into one short task. Desktop follows the Settings update dialog. Phone follows the bottom sheet from the same flow. The sample below represents the initial content in either surface. Each method is an action.

    Install public key                         Close
    kandev@127.0.0.1:22080

    Use SSH password                              ›
    Use an existing identity                      ›
    Copy public key                               ›

[Implement and exercise the installation surface](task-01-installation-surface.md). Evaluate the choice screen, credential entry, manual copy, review, failure and return on the seeded connection. Review matching before/after screenshots in the user's dark desktop layout and on phone.

[Correct the connection page](task-02-connection-page.md) covers the companion screenshot. Keep live login primary, with local troubleshooting below it. A trusted server needs one compact status row. An observation of the same key reports a match and closes without writing. This work can proceed independently of the installation surface.
