---
status: current
system: desktop
requirements:
  - REQ-DESKTOP-DESKTOP-TAURI-APP-001
---

# Desktop D-Bus dependencies

## Purpose and boundaries

The desktop shell owns native notifications, external links, and application
activation. Linux notification delivery and single-instance activation share
the desktop application's D-Bus dependency. The app keeps the existing
[Tauri shell command and permission boundary](desktop-tauri-app.md#desktop-bridge-and-permissions).

| Acceptance criteria | Boundary |
| --- | --- |
| `AC-DESKTOP-DESKTOP-TAURI-APP-001.5`, `.13` | Validated external links |
| `AC-DESKTOP-DESKTOP-TAURI-APP-001.8`, `.15` | Native notification delivery |
| `AC-DESKTOP-DESKTOP-TAURI-APP-001.22` | Single-instance activation |

## Dependency ownership

- Retain `tauri-plugin-notification` 2.3.3 and resolve `notify-rust` 4.19.1 in
  the desktop lockfile. The plugin's existing dependency range allows the
  version that uses `zbus` 6 on Linux. Kandev continues to own origin and
  payload validation, permission checks, and notification deduplication.
- Call `open::that_detached` directly on Linux and Windows from the existing
  validated external-link handler. The current opener plugin already delegates
  that operation to this function. The shell exposes one validated
  external-link command. Removing the plugin eliminates the file-reveal
  dependency. macOS keeps its managed
  `/usr/bin/open` child. Regenerate Tauri's checked-in ACL schemas with the
  narrower plugin set and verify the app command still requires the owned
  backend origin.
- Use the published `tauri-plugin-single-instance` 2.4.3 source as a small
  in-tree path dependency with its upstream licenses and provenance. Port the
  Linux implementation to the asynchronous `zbus` 6 API using the upstream
  [single-instance migration](https://github.com/tauri-apps/plugins-workspace/pull/3759)
  as a reference. Keep the existing Mac and Windows implementations. Pin the
  Linux dependency floor at 6.9.0. Use the same well-known bus name, callback
  payload, argument forwarding, and name release on normal exit. The primary
  connection keeps servicing callbacks on zbus's default runtime after
  synchronous Tauri setup returns. Setup and normal exit call zbus's
  runtime bridge from the Tauri event loop. Preserve the explicit
  temporary launch path, which bypasses the GUI single-instance plugin.

Cargo must resolve every `zbus` lockfile entry to 6.9.0 or a newer patched
release. Record the former release archive digest and the local migration in
the vendored crate attribution. The checked-in Cargo audit configuration and
Rust 1.90 compatibility floor apply to the entire desktop dependency graph.

## Failure and recovery

Native link launch failures propagate through the current app command error.
Denied or unavailable notifications follow the desktop shell's existing
permission and display-failure outcomes. A Linux second launch must confirm
its handoff to the primary before reporting success. On quit, releasing the
bus name allows a later process to become the primary.

## Reference

[RustSec advisory RUSTSEC-2026-0724](https://rustsec.org/advisories/RUSTSEC-2026-0724.html)
sets the minimum patched D-Bus client version.
