---
id: "04-plugin-docs-update"
title: "Public plugin documentation for opt-in HTTP transport"
status: done
wave: 3
depends_on:
  - "01-origin-policy-and-inspection"
plan: "plan.md"
requirements:
  - REQ-PLUGINS-REPOSITORY-TASK-CREATION-002
acceptance_criteria:
  - AC-PLUGINS-REPOSITORY-TASK-CREATION-002.10
system_design:
  - ../../specs/plugins/system-design/repository-provider-task-creation.md
---

# Task 04: Public plugin documentation for opt-in HTTP transport

## Summary

Update public Kandev operator and plugin-author documentation to document the
admin-only `Allow insecure HTTP clone URLs` plugin setting, state that plugin
repository clone URLs require HTTPS by default (HTTP requires an administrator
to enable `Allow insecure HTTP clone URLs` in Settings > Plugins), warn that Git credentials
travel in cleartext over HTTP, and recommend a TLS reverse proxy for production.

## In scope

- Update `docs/public/plugins.md` (operator plugin management page) to document the **Repository transport > Allow insecure HTTP** setting on **Settings > Plugins > `<plugin>`** for repository-provider plugins, its default-off state, the cleartext-credential warning, and the TLS reverse-proxy recommendation for production.
- Update `docs/public/plugins-authoring.md` around `repositories.inspect` descriptor validation (`clone_url` and `provider_host` HTTPS default, opt-in `Allow insecure HTTP` exact-origin HTTP behavior, cleartext token warning, and production TLS reverse-proxy recommendation).
- Update `docs/public/plugins-manifest.md` around `repository_providers` to document the default HTTPS requirement and the admin opt-in for intranet HTTP code hosts.
- Validate public docs and specification metadata links.

## Out of scope

- Backend or frontend production code changes.
- Rewriting unrelated plugin documentation sections or screenshots.

## Acceptance

- `docs/public/plugins.md`, `docs/public/plugins-authoring.md`, and `docs/public/plugins-manifest.md` clearly document the operator toggle, default HTTPS enforcement, HTTP rejection until opt-in is enabled, exact-origin scoping, cleartext credential risks, and TLS reverse-proxy guidance for production.
- Public docs validation (`node scripts/validate-public-docs.mjs`) and spec/docs checks pass cleanly.

## Verification

```bash
node scripts/validate-public-docs.mjs
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
```

## Files likely touched

- `docs/public/plugins.md`
- `docs/public/plugins-authoring.md`
- `docs/public/plugins-manifest.md`

## Dependencies

- `01-origin-policy-and-inspection`

## Risks

None.

## Parallelism

`parallel-safe` (disjoint `docs/public/*` files alongside Task 03; do not launch subagents without explicit user authorization)

## Inputs

- `docs/specs/plugins/requirements/repository-provider-task-creation.md` (`AC-PLUGINS-REPOSITORY-TASK-CREATION-002.10`)
- `docs/public/README.md`
- `docs/public/plugins.md`
- `docs/public/plugins-authoring.md` (lines 2685-2820)
- `docs/public/plugins-manifest.md` (lines 325-345)

## Results

Implemented.

- `docs/public/plugins.md` documents the admin-only `Allow insecure HTTP` setting, exact-origin HTTP admission, fail-closed disable behavior, cleartext warning, and TLS reverse-proxy recommendation.
- `docs/public/plugins-authoring.md` documents HTTPS default behavior for plugin repository descriptors, the host-managed admin opt-in, unchanged `pluginsdk` contract, and credential warning.
- `docs/public/plugins-manifest.md` documents `repository_providers` HTTPS default, host-managed opt-in, and production TLS guidance.

### Verification commands

- `node scripts/validate-public-docs.mjs` -> passed (56 published docs pages).
- `python3 scripts/list-docs.py validate` -> passed (471 decisions, 2151 specifications).
- `python3 scripts/lint-spec-files.py --all` -> passed.
