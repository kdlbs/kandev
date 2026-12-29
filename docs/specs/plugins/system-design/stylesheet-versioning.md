---
status: current
system: plugins
requirements:
  - REQ-PLUGINS-STYLES-001
---

# Plugin stylesheet versioning

## Requirement mapping

[Release URLs](#release-urls) covers REQ-PLUGINS-STYLES-001 for all host-loaded plugin styles.

## Release URLs

At startup, backendapp's `bootActivePlugins` supplies `styleUrls`. During activation,
`toActivePlugin` builds the same list from the installed record. Both
`pluginStyleURLs` functions shall use the same installed version as the bundle
for each entry, in manifest order. For example, version `1.2.3+build` and
`/ui/plugin.css` produce `/api/plugins/acme/ui/ui/plugin.css?v=1.2.3%2Bbuild`.
Encode the version as a query value so build metadata survives URL parsing.
Use the same query key order at startup and during live activation.
Preserve other query fields and fragments, placing a single host version
parameter before any fragment. Keep absent or empty lists omitted.

The host passes the URLs through `injectStyles`, retaining origin resolution
and link cleanup. The authenticated file handler resolves the current install
by plugin ID and path. The query separates browser cache entries and grants
no access to historical versions. No manifest or storage migration is needed.

## Failure and recovery

Keep existing revalidation for same-version replacements. A failed link can
leave controls unstyled until a successful load. Inspect link URLs and network
responses alongside the bundle version to distinguish a stale URL from a
missing file. No retry loop, cache purge or loading barrier is introduced.
