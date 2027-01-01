---
id: external-agent-access-04
title: Native remote CLI
status: done
wave: 4
depends_on:
  - external-agent-access-03
plan: plan.md
requirements:
  - REQ-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-004
  - REQ-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-005
acceptance_criteria:
  - AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-004.3
  - AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-005.1
  - AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-005.2
  - AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-005.3
  - AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-005.4
  - AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-005.5
system_design:
  - ../../specs/integrations/system-design/external-agent-access.md
---

# Native remote CLI

## Scope

Add `kandev remote` to the native launcher and help. Use the generated HTTP
client for discovery, task reads, and task creation. Expose the release's
embedded OpenAPI bytes with `kandev remote openapi`. Document the CLI in the
public guide and add examples to the skill. Account token management belongs
to Settings.

Read `KANDEV_REMOTE_URL` and `KANDEV_AGENT_TOKEN` in the remote command. Use
the normalized origin plus the OpenAPI server URL for the generated client.

## Acceptance

1. The native command reaches the selected API from an empty local Kandev
   home. It discovers workspaces and agents, creates a task, reads it, and
   returns the same task ID on retry with the same external ID.
2. HTTP commands use JSON stdout and bounded, credential-free stderr on
   failure. Auth headers go to the requested origin only. Cloudflare Access
   credentials pass as their own header pair.
3. The standard runtime exposes `remote` help and offline OpenAPI export.
   The export matches the published YAML byte for byte.

## Files and dependencies

- `apps/backend/internal/launcher/{launcher.go,cli/help.go}`.
- `apps/backend/internal/launcher/remote/` for command parsing and HTTP output.
- `apps/backend/internal/externalagent/apiv1/` for the generated client and
  the embedded spec.
- `docs/public/{cli.md,external-agent-access.md}` and
  `skills/kandev-external/` for matching instructions.

Work order 02 supplies the typed client. Work order 03 supplies the published
asset layout for the CLI export check and creates the guide and skill files
that this order adds examples to. Reuse the packaged native executable and
the npm shim's existing argument forwarding. [Remote CLI design](../../specs/integrations/system-design/external-agent-access.md#remote-cli)

## Verification

Exercise the normal `kandev remote` entry point against a disposable backend.
Use confirmed token scope, read and create operations, and replay checks.
Use an HTTP fixture to cover client errors, redirects, header delivery, and
safe diagnostics. Confirm that help and export work from an empty home
without network access. Compare the exported bytes with the canonical file,
the staged standalone YAML, and the schema entry in the staged skill ZIP.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./cmd/kandev ./internal/launcher \
  ./internal/launcher/cli ./internal/launcher/remote ./internal/backendapp \
  -run '^(TestRemoteCLI.*|TestExternalAgentAPIRemoteCLI.*|TestHelpDescribesPublicCommands|TestRunVersionJSON|TestDispatchDefaultsToLauncherMode)$' -count=1)
make -C apps/backend check-external-openapi
node --test apps/cli/bin/native-shim.test.mjs
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
```

## Results

Implemented `kandev remote` in the native launcher before local startup. The
commands use the generated HTTP client, send the bearer and optional Cloudflare
Access headers to the selected origin, reject redirects, bound responses, and
export the embedded OpenAPI bytes offline.

Evidence:

- `go test -trimpath ./internal/launcher/remote ./internal/launcher ./internal/launcher/cli -run '^(TestRemoteCLI.*|TestHelpDescribesPublicCommands|TestRunVersionJSON)$' -count=1`
- `make -C apps/backend check-external-openapi`
- `node --test apps/cli/bin/native-shim.test.mjs`
- `node --test scripts/validate-public-docs.test.mjs`
- `node scripts/validate-public-docs.mjs`

A built native binary exported `kandev remote openapi` byte-identically to
`apps/backend/internal/externalagent/apiv1/openapi.yaml` from an empty home.


Review follow-up: CLI diagnostics redact the external bearer and Cloudflare
credentials before formatting, and a successful response must contain valid
JSON before anything is written to stdout.
