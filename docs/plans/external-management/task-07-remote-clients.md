---
id: external-management-07
title: Remote CLI and portable onboarding
status: done
wave: 6
depends_on:
  - external-management-05
  - external-management-06
plan: plan.md
requirements:
  - REQ-INTEGRATIONS-EXTERNAL-MANAGEMENT-006
acceptance_criteria:
  - AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-006.1
  - AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-006.2
  - AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-006.3
system_design:
  - ../../specs/integrations/system-design/external-management.md
---

# Remote CLI and portable onboarding

## Summary

Let any HTTPS client use the published management contract. Offer the same
operations in the existing remote CLI and describe their use in the
portable skill and public guide.

## In scope

- Add CLI commands for capabilities and workspace management, task
  lifecycle, sessions, questions, workflows and steps, and agent profiles.
  Use the generated client and JSON files for structured bodies. Support
  native task delete preflight, confirmation, and conflict outcomes.
- Update the skill, API reference, public guides, and CLI help. Explain
  workspace and action choices, the host authority of execution
  configuration, permanent deletion, request IDs, and retries.
  Document rotation through replacement and revocation and publish the
  existing API prefix with proxy write limits. Describe the log fields and
  deployment retention used for attribution. Give HTTP and CLI examples.
- Verify that the existing release assets include the new operations and
  the same schema bytes as the offline CLI export.

## Out of scope

- A new launcher, runtime, proxy integration, or vendor-specific SDK.
- Changing the existing release asset names or version channels.

## Acceptance

1. Generic HTTPS and native CLI callers can discover rights, manage a
   resource, resolve a question, and handle denied or stale outcomes from
   the same server contract.
2. CLI output and diagnostics preserve JSON parsing, exit status, redaction,
   redirect handling, and offline OpenAPI export.
3. Stable release assets and Nightly instructions give callers the
   matching skill and OpenAPI. Client configuration consists of the
   origin and its credentials.

## Verification

Test representative commands from every operation family, with a stale
preview, lost-response receipt, missing opt-in, and authentication
failure. Include two arbitrary client labels and check an equivalent
request with a standard HTTP client. Check the release ZIP and CLI YAML
bytes against the source schema. Update public documentation through the
existing guide and coverage manifest.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/launcher/remote ./internal/launcher -run '^TestRemoteCLI' -count=1)
make -C apps/backend check-external-openapi
bash scripts/release/external-agent-assets.test.sh
python3 .github/scripts/release-workflow-contract_test.py
node scripts/validate-public-docs.mjs
```

Record the isolated HTTP fixture and any live deployment checks separately.

## Files likely touched

- `apps/backend/internal/launcher/{remote,cli}/`
- `skills/kandev-external/SKILL.md` and `references/api.md`
- `docs/public/{external-agent-access.md,cli.md,coverage.json}`

## Dependencies and risks

Requires the management operation catalog from 05 and account UI from 06.
Use the final generated client after the serial API work orders merge.
The skill applies to any HTTPS client. After an uncertain mutation
outcome, the caller reads the receipt or resource before repeating the
operation.

## Inputs

- [HTTP and clients design](../../specs/integrations/system-design/external-management.md#http-and-clients)
- [Original remote CLI work order](../external-agent-access/task-04-remote-cli.md)
- Existing contract generation and release packaging tests.

## Results

Focused remote CLI and launcher tests passed for all route families,
including authorization failures, stale previews, message receipts, and
request-file validation. OpenAPI generation, release asset staging and
verification, the release workflow contract, and public docs checks passed.
The built CLI's offline OpenAPI output and the skill ZIP's OpenAPI file
both matched the source schema byte for byte.
