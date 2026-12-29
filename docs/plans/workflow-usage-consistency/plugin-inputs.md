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

Plugin base revision is `80c25ba8fa069a07cba5c50e1541875da72266be`. The working change includes the unsaved label,
its bundle regression, and the hover persistence regression alongside explicit
Refresh. The pinned SDK is v0.11.0. The host-only darwin-arm64 package built
with `make verify-package-host KANDEV_PACK_ROOT=<core checkout>` and verified
its manifest, executable and UI checksums. Archive SHA-256:
`4af1b7cde05fee6be16d8fff27df290af0e6a78bee50811233dab3d878f81dad`.
This package identifies the current candidate before the planned delta protocol
and does not prove bounded collection or timed claim attribution.

Changed plugin inputs, SHA-256:

- `ui/bundle.js`: `2b04fd27869e965dc00e433b526bf1972064bc9573f969bb838362e5021eb1fe`
- `test/bundle.test.mjs`: `e3a53433172ba7309dbe05be66d010671f14c53d5c86a934dbac2952cb33cff0`
- `server/responsive_usage_test.go`: `1d0f7524d061256080382ac495214b976c16c5c223dbc87e0ce7ee4168b04b2d`
