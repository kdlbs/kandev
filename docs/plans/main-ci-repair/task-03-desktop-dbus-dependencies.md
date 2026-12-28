---
id: "03-desktop-dbus-dependencies"
specification_version: 1
title: Desktop D-Bus dependencies
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-DESKTOP-DESKTOP-TAURI-APP-001
acceptance_criteria:
  - AC-DESKTOP-DESKTOP-TAURI-APP-001.5
  - AC-DESKTOP-DESKTOP-TAURI-APP-001.8
  - AC-DESKTOP-DESKTOP-TAURI-APP-001.13
  - AC-DESKTOP-DESKTOP-TAURI-APP-001.15
  - AC-DESKTOP-DESKTOP-TAURI-APP-001.22
system_design:
  - ../../specs/desktop/system-design/desktop-dbus-dependencies.md
---

# Task 03 Desktop D-Bus dependencies

## Summary

Make the locked desktop graph resolve the patched `zbus` 6.9.0 or newer.
Three paths must be addressed. The notification plugin 2.3.3 allows
`notify-rust` 4.19.1. Tauri's published opener and single-instance crates
still require `zbus` 5 in their Linux dependencies.

## In scope

- Keep the notification plugin pinned and update `notify-rust` to 4.19.1.
- Remove the opener plugin registration and use its existing `open` 5.4.0
  backend directly for validated external links on Linux and Windows.
  Keep the macOS managed-child implementation. Regenerate affected
  checked-in Tauri schemas from the desktop build.
- Bring in the released single-instance crate 2.4.3 with license files and
  source attribution. Port its Linux backend to the patched `zbus` 6
  API, scoped to native connection lifetime, callback delivery, and name
  release. Keep the existing package ID, activation callback, platform
  adapters, and temporary-process bypass.
- Extend the existing Linux smoke's normal-launch scenario to launch a
  second process on an isolated session bus and assert one backend,
  primary focus, and re-acquisition after exit. Temporary windows retain
  their separate isolation scenario.

## Out of scope

Updating the Tauri major version, audit exceptions, new frontend IPC
permissions, changing the notification product flow, and releasing desktop
artifacts.

## Acceptance

1. The complete lockfile resolves patched `zbus` only and the checked-in
   Cargo Audit setup reports success.
2. The desktop feature builds. External URLs still pass through the
   origin and destination checks, and native notification test delivery
   still uses the OS integration.
3. On Linux, a secondary launch on the same bus activates the primary
   without starting another backend. After exit, a fresh normal process
   can start. The existing temporary recovery smoke still passes.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/desktop/src-tauri/.cargo/audit.toml",
    "apps/desktop/src-tauri/Cargo.toml",
    "apps/desktop/src-tauri/Cargo.lock",
    "apps/desktop/src-tauri/build.rs",
    "apps/desktop/src-tauri/src/main.rs",
    "apps/desktop/src-tauri/src/external_links.rs",
    "apps/desktop/src-tauri/src/native_notifications.rs",
    "apps/desktop/src-tauri/capabilities/default.json",
    "apps/desktop/src-tauri/gen/schemas/acl-manifests.json",
    "apps/desktop/src-tauri/gen/schemas/desktop-schema.json",
    "apps/desktop/src-tauri/gen/schemas/linux-schema.json",
    "apps/desktop/src-tauri/gen/schemas/macOS-schema.json",
    "apps/desktop/e2e/desktop-launch-smoke.mjs",
    "apps/desktop/e2e/x11-window-input.c",
    ".github/workflows/cargo-audit.yml",
    ".github/workflows/e2e-tests.yml",
    "apps/desktop/src-tauri/vendor/tauri-plugin-single-instance/Cargo.toml",
    "apps/desktop/src-tauri/vendor/tauri-plugin-single-instance/README.md",
    "apps/desktop/src-tauri/vendor/tauri-plugin-single-instance/LICENSE.spdx",
    "apps/desktop/src-tauri/vendor/tauri-plugin-single-instance/LICENSE_APACHE-2.0",
    "apps/desktop/src-tauri/vendor/tauri-plugin-single-instance/LICENSE_MIT",
    "apps/desktop/src-tauri/vendor/tauri-plugin-single-instance/src/lib.rs",
    "apps/desktop/src-tauri/vendor/tauri-plugin-single-instance/src/platform_impl/linux.rs",
    "apps/desktop/src-tauri/vendor/tauri-plugin-single-instance/src/platform_impl/macos.rs",
    "apps/desktop/src-tauri/vendor/tauri-plugin-single-instance/src/platform_impl/windows.rs",
    "apps/desktop/src-tauri/vendor/tauri-plugin-single-instance/src/semver_compat.rs"
  ],
  "scenarios": [
    {
      "id": "desktop-patched-dbus-graph",
      "ac": [
        "AC-DESKTOP-DESKTOP-TAURI-APP-001.22",
        "AC-DESKTOP-DESKTOP-TAURI-APP-001.8"
      ],
      "owner": "03-desktop-dbus-dependencies",
      "setup": "Use the candidate lockfile, Cargo Audit 0.22.2, and the workflow audit configuration.",
      "action": "Inspect all zbus resolutions and run cargo audit.",
      "expected": "Only a patched zbus version is present and the audit succeeds.",
      "check": "cargo tree --locked with all targets and cargo audit.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "linux-single-instance-with-patched-dbus",
      "ac": [
        "AC-DESKTOP-DESKTOP-TAURI-APP-001.22"
      ],
      "owner": "03-desktop-dbus-dependencies",
      "setup": "Use a release-shaped desktop binary, an isolated Linux session bus and display, and the normal-launch fake runtime.",
      "action": "Start the primary, start a secondary, quit the primary, then launch a fresh primary.",
      "expected": "The first window activates on relaunch, one backend owns the initial window, and the final launch acquires the vacated bus name.",
      "check": "The Linux single-instance desktop smoke under dbus-run-session.",
      "surfaces": []
    },
    {
      "id": "desktop-native-bridges",
      "ac": [
        "AC-DESKTOP-DESKTOP-TAURI-APP-001.5",
        "AC-DESKTOP-DESKTOP-TAURI-APP-001.8",
        "AC-DESKTOP-DESKTOP-TAURI-APP-001.13",
        "AC-DESKTOP-DESKTOP-TAURI-APP-001.15"
      ],
      "owner": "03-desktop-dbus-dependencies",
      "setup": "Build the desktop runtime and use an isolated desktop with a session notification service and default browser.",
      "action": "Open a permitted help URL and send a notification from Settings. Check a denied URL with the existing validation tests.",
      "expected": "The browser receives the validated URL, a notification arrives through the native service, and the command rejects the denied destination.",
      "check": "Run the existing feature-gated Rust tests and a focused native smoke with the built app.",
      "surfaces": []
    }
  ]
}
```

## Verification

Run the resolution and audit before the desktop build. Read the reported
version and its reverse dependency tree to verify every path. The runtime build needs Linux GTK and WebKit development headers. Use a
native desktop development host or the existing desktop CI image.

```bash
(cd apps/desktop/src-tauri && cargo tree --locked --features desktop-runtime --target all -i zbus)
(cd apps/desktop/src-tauri && cargo audit)
(cd apps/desktop/src-tauri && cargo +1.90.0 test --locked --features desktop-runtime)
(cd apps && pnpm install --frozen-lockfile)
(cd apps && dbus-run-session -- pnpm --filter @kandev/desktop e2e)
dbus-run-session -- node apps/desktop/e2e/desktop-launch-smoke.mjs --single-instance
git diff --check
```

For the native bridge smoke, run the built desktop on a private session bus
with a notification service and a configured browser. Open Help and use
**Settings → Notifications → Send test notification**. Verify the browser
launch and the notification delivery. Compare generated schema changes to
the existing custom-command grants. For cross-platform delivery, run the
existing desktop validation builds on macOS and Windows when authorized.
The notification upgrade moves a Windows transitive dependency, and both
platforms compile the shared desktop bridge code.

## Files likely touched

- `apps/desktop/src-tauri/Cargo.toml` and `Cargo.lock`
- `apps/desktop/src-tauri/src/main.rs` and `src/external_links.rs`
- `apps/desktop/src-tauri/gen/schemas/` generated ACL and desktop schemas
- `apps/desktop/src-tauri/vendor/tauri-plugin-single-instance/` manifest, source, licenses, and source attribution
- `apps/desktop/e2e/desktop-launch-smoke.mjs`

## Dependencies

None. Native checks need Rust 1.90, desktop OS libraries, a D-Bus test session
and display, and the platform bundle toolchain. Cargo Audit is an independent
check and requires no GUI environment.

## Risks

The Linux primary connection must remain live after setup returns. Confirm
that its callback can run while a second instance waits for handoff, and
that normal exit releases the name. Scope Rust and native smoke evidence to
the tested platform.

## Results

Cargo Audit 0.22.2 passed on the candidate. The local Tauri bundler hit the host
inotify quota. The Cargo release build with `desktop-runtime,tauri/custom-protocol`
passed the existing Linux startup and recovery smoke, the isolated single-instance
smoke, and the native notification and external-link checks. Installer packaging
remains for hosted CI.

```json
[
  {
    "id": "desktop-patched-dbus-graph",
    "attempt": 1,
    "revision": "479299fbc793ad4188691ad304f2f09b75e27bdd+worktree",
    "digest": "8b194454c3848f1d4a39a5645e5424a14544ce160ce305bbd888500cdc92614a",
    "observed": "The all-target Cargo tree had one zbus 6.9.0. Cargo Audit 0.22.2 passed against the checked-in configuration.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/main-ci-repair.L7cw6ezE/desktop-audit.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/main-ci-repair.L7cw6ezE/desktop-audit.log": "582162a46ff208dfe698ac6dd5399c6dc85f80ff31bbbc6eddf734c0ed508397"
    },
    "verdict": "pass"
  },
  {
    "id": "linux-single-instance-with-patched-dbus",
    "attempt": 1,
    "revision": "479299fbc793ad4188691ad304f2f09b75e27bdd+worktree",
    "digest": "8b194454c3848f1d4a39a5645e5424a14544ce160ce305bbd888500cdc92614a",
    "observed": "On a private Linux session bus the secondary focused the primary, the original backend stayed live, and a fresh launch started after normal quit.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/main-ci-repair.L7cw6ezE/desktop-single-instance.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/main-ci-repair.L7cw6ezE/desktop-single-instance.log": "978d322c4a96fd3f765ed1ace2fed65df4aec22f0b8eaf5b0971b3370eed59eb"
    },
    "verdict": "pass"
  },
  {
    "id": "desktop-native-bridges",
    "attempt": 1,
    "revision": "479299fbc793ad4188691ad304f2f09b75e27bdd+worktree",
    "digest": "8b194454c3848f1d4a39a5645e5424a14544ce160ce305bbd888500cdc92614a",
    "observed": "Rust 1.90 passed 121 desktop tests and built the runtime. The live bridge rejected a loopback URL, dispatched the allowed URL to the browser fixture, and delivered the expected notification through the session bus.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/main-ci-repair.L7cw6ezE/desktop-rust.log",
      "/home/worker/.cache/kdev-control/runs/main-ci-repair.L7cw6ezE/desktop-release.log",
      "/home/worker/.cache/kdev-control/runs/main-ci-repair.L7cw6ezE/desktop-bridges.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/main-ci-repair.L7cw6ezE/desktop-rust.log": "874d79965a77f42dadc88cdd9e37fed9a50199bfcbc7be658b3b4072d32b2cdf",
      "/home/worker/.cache/kdev-control/runs/main-ci-repair.L7cw6ezE/desktop-release.log": "32560872199000acb6fe7d5e991d3ef2b1c5dc6d3f135c670b92975124cd0092",
      "/home/worker/.cache/kdev-control/runs/main-ci-repair.L7cw6ezE/desktop-bridges.log": "edb31d84a84dbe2ab28681723d78493860c0d9064ad12e33cf15576a284e052a"
    },
    "verdict": "pass"
  },
  {
    "id": "desktop-patched-dbus-graph",
    "attempt": 2,
    "revision": "559c7309ee5f083ab9bdb3b5e39d1d46ab537a11+worktree",
    "digest": "22305d8664d628ad82e377fb3c47320b6d2dc54aaf4f209711a5bd64444a4d43",
    "observed": "The all-target tree contains one zbus 6.9.0. Cargo Audit 0.22.2 passed.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/main-ci-repair.L7cw6ezE/desktop-audit-final.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/main-ci-repair.L7cw6ezE/desktop-audit-final.log": "0866278b5e4b6eb4ab782d1b424e6c918cdfd0f0f10b22b383d5634582a770d1"
    },
    "verdict": "pass",
    "resolution": "Rechecked after giving the standalone launch smoke its own preferred port."
  },
  {
    "id": "linux-single-instance-with-patched-dbus",
    "attempt": 2,
    "revision": "559c7309ee5f083ab9bdb3b5e39d1d46ab537a11+worktree",
    "digest": "22305d8664d628ad82e377fb3c47320b6d2dc54aaf4f209711a5bd64444a4d43",
    "observed": "On the packaged-protocol binary, a secondary launch focused the first window without changing the backend. A fresh launch succeeded after quit.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/main-ci-repair.L7cw6ezE/desktop-single-instance-packaged.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/main-ci-repair.L7cw6ezE/desktop-single-instance-packaged.log": "7088ea1af5d10ce57341eb88065b4d7892fa2a7a450f41cad5faf49960f3b014"
    },
    "verdict": "pass",
    "resolution": "Rechecked after giving the standalone launch smoke its own preferred port."
  },
  {
    "id": "desktop-native-bridges",
    "attempt": 2,
    "revision": "559c7309ee5f083ab9bdb3b5e39d1d46ab537a11+worktree",
    "digest": "22305d8664d628ad82e377fb3c47320b6d2dc54aaf4f209711a5bd64444a4d43",
    "observed": "All 121 enabled desktop tests passed. The packaged-protocol runtime built, passed the full Linux desktop smoke, and exercised URL validation and D-Bus notification delivery.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/main-ci-repair.L7cw6ezE/desktop-rust-final.log",
      "/home/worker/.cache/kdev-control/runs/main-ci-repair.L7cw6ezE/desktop-custom-protocol.log",
      "/home/worker/.cache/kdev-control/runs/main-ci-repair.L7cw6ezE/desktop-e2e-custom.log",
      "/home/worker/.cache/kdev-control/runs/main-ci-repair.L7cw6ezE/desktop-bridges-packaged.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/main-ci-repair.L7cw6ezE/desktop-rust-final.log": "8dccb3a916a4479667363fb221cdcb85c4625fca1fcb66e20b7d9430902ea71d",
      "/home/worker/.cache/kdev-control/runs/main-ci-repair.L7cw6ezE/desktop-custom-protocol.log": "2b8d0be66c12dc9e95f5a366ceee21d176473d1e7721ec5813bb51a9b8dd281e",
      "/home/worker/.cache/kdev-control/runs/main-ci-repair.L7cw6ezE/desktop-e2e-custom.log": "1716e988a628d0569e32e8e8fb4391ec66ffef2d1e163811583b168939878553",
      "/home/worker/.cache/kdev-control/runs/main-ci-repair.L7cw6ezE/desktop-bridges-packaged.log": "5fde8403db7409dcb80ad9f2c2fdd2783b0d0ba7dda3172280ca5271917379e4"
    },
    "verdict": "pass",
    "resolution": "Rechecked after giving the standalone launch smoke its own preferred port."
  }
]
```
