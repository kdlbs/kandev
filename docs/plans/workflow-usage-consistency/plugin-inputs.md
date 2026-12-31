# Session Cost companion source

Repository: kdlbs/kandev-plugin-session-cost. Attached task checkout:
`../kdlbs-kandev-plugin-session-cost-main` relative to the core repository.
This document is an external input manifest, not plugin source or test proof.

Owned files for task 03: server/plugin.go, server/canonical_usage.go,
server/collector.go, server/source_reader.go, ownership refresh queue helpers,
ui/bundle.js, server/hover_persistence_test.go (planned), existing canonical and
collector tests, test/bundle.test.mjs, README.md. Orders 05 and 06 own reader-rs/src/{main,history,scoped,vibe}.rs,
server/{source_reader,usage_ownership,collector,responsive}.go and their tests,
including planned server/bounded_collection_test.go and
server/agent_reported_usage_test.go, plus server/live_usage_action.go and ui/bundle.js. Task 04 additionally owns
manifest.yaml and missing-config defaults in server/collector.go.

At implementation start record actual HEAD, dirty diff, source/test file hashes,
manifest version, SDK pin and package SHA256 in scenario evidence. Rehash and
rerun affected core integrated scenarios whenever a sibling input changes;
core plan input hashing alone cannot detect sibling changes. Keep plugin edits
in this repository, never in the core fixture. Read any newly present local
AGENTS.md and actual Makefile before using the listed commands. Installed
package smoke tests are mandatory; host mocks alone cannot prove hover saving.

Existing companion packages remain independent historical evidence. Do not copy
their pass statuses onto new changes. New version/release publishing remains
outside this planning turn.


## Current candidate checks

Plugin revision `8b236094701bffe1eb05db56f2fcf9014c5351c5` on top of release 0.19.0
contains bounded collection, the unsaved label and the hover persistence regression. The
pinned SDK is v0.11.0. `make verify-package-host KANDEV_PACK_ROOT=<core checkout>` built
and verified the darwin-arm64 package. Archive SHA-256:
`9278a453d47124537b904e0e62580ce3412eee72de388084aefebafe6860750c`.

The installed desktop and phone scenarios used this package. It does not contain the
agent-reported skip, delta publication or message times.

## Job 2B working-tree snapshot

Base revision `5a51e4c` (release 0.21.0) with uncommitted changes in
`reader-rs/src/{history,main,scoped}.rs`,
`server/{agent_reported,collector,live_usage_action,plugin,responsive,source_reader,usage_ownership}.go`,
the corresponding tests, `ui/bundle.js`, `manifest.yaml` (`min_kandev_version`
0.112.0) and `Makefile` (`kandev-sdk-check@v0.12.0`). `go.mod` targets
`github.com/kdlbs/kandev/pluginsdk v0.12.0`; tests ran with a temporary local
`replace` to `../kdlbs-kandev/pluginsdk` that was removed before reporting.
The SDK release tag `v0.12.0` originates from host `0.112.0`; until that host
release and SDK publication complete, `go.sum`, `make sdk-check` and
`make verify-package-host` cannot be finalized and no candidate package digest
exists. All changed plugin files were verified by plugin Go, 115 bundle tests
and Rust reader 77 tests against the local SDK checkout.
