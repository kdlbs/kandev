---
status: active
system: release
created: 2026-11-09
owners:
  - kandev
---

# npm Publication Reliability Requirements

## Overview

Release maintainers need publication results that distinguish registry delay from authentication errors.
They also need safe recovery after npm accepts an upload.
The release system owns these delivery checks and their operational reports.

The [SDK distribution contract](../../plugins/requirements/sdk-distribution.md) owns SDK identity, compatibility, bootstrap, and public consumer verification.
This document adds delivery requirements without changing that contract.

## Terminology

- **Accepted upload:** The npm publication command exits successfully.
  Public availability remains unconfirmed until a registry read finds the version.
- **Uncertain upload:** The command fails without proving whether npm accepted its write.
  A recorded attempt with an unknown outcome is also uncertain.
- **Observation window:** The time during which the release checks public registry visibility.
- **Normal Stable release:** A real Stable bump, excluding dry runs, desktop validation, and existing-tag backfills.

## Requirements

### REQ-RELEASE-NPM-PUBLICATION-001: Bounded SDK registry observation

**Intent:** Registry propagation shall not cause an immediate failure after a valid SDK upload.

#### Acceptance criteria

- **AC-RELEASE-NPM-PUBLICATION-001.1:** After an accepted or uncertain SDK upload, the release shall check public version visibility for up to ten minutes.
  It shall perform a final check at the deadline and proceed as soon as it verifies the version.
- **AC-RELEASE-NPM-PUBLICATION-001.2:** After an SDK channel update, the release shall use the same observation window for a stale dist-tag.
  A matching version that appears after 309 seconds shall remain recoverable within that window.
- **AC-RELEASE-NPM-PUBLICATION-001.3:** Each execution shall attempt the SDK upload at most once.
  An uncertain response shall cause registry reads, without repeating the write.
  The same rule shall apply to a dist-tag update.
- **AC-RELEASE-NPM-PUBLICATION-001.4:** Missing visibility shall never authorize conflicting bytes, invalid provenance, a newer-channel downgrade, or an unverified consumer.
  A failed registry read shall remain an error, rather than evidence of absence.
- **AC-RELEASE-NPM-PUBLICATION-001.5:** A later execution shall verify and reuse an already published matching version.
  It shall resume unfinished channel promotion and public verification without another upload.
- **AC-RELEASE-NPM-PUBLICATION-001.6:** During either observation window, the release shall retry transport timeouts, connection failures, HTTP 429, and HTTP 5xx responses.
  If the final read fails, report a registry read error.
  A definitive authentication, metadata, or integrity error shall stop verification immediately.

### REQ-RELEASE-NPM-PUBLICATION-002: Actionable publication diagnostics

**Intent:** A maintainer shall identify the failed phase and safe recovery action from the job output.

#### Acceptance criteria

- **AC-RELEASE-NPM-PUBLICATION-002.1:** SDK logs shall identify the package, version, phase, observation attempt, elapsed time, and next wait.
  They shall distinguish accepted writes from uncertain writes.
- **AC-RELEASE-NPM-PUBLICATION-002.2:** Errors shall distinguish authentication or authorization rejection, registry read failure, visibility timeout, identity conflict, and consumer verification failure.
  A visibility timeout after command success shall state which write npm accepted.
  A dist-tag failure shall not change an already confirmed publication state.
- **AC-RELEASE-NPM-PUBLICATION-002.3:** Success and failure summaries shall show confirmed publication, channel promotion, the channel write outcome, and consumer verification states.
  Failure summaries shall identify the last confirmed phase and the next recovery action.
  Unknown publication state shall remain explicit.
- **AC-RELEASE-NPM-PUBLICATION-002.4:** Command output and summaries shall exclude credentials, bearer and Basic authorization headers, including Proxy-Authorization, signed request URLs, and raw authentication responses.
  Retained output shall have a finite size limit.
- **AC-RELEASE-NPM-PUBLICATION-002.5:** Recovery guidance shall preserve the existing signed SDK candidate and version.
  For a registry delay, direct the maintainer to retry the same release.
  For a rejected upload, identify the publisher configuration and how to retry the signed release after correction.
  Give a separate recovery reason when the attempt history cannot be established.
- **AC-RELEASE-NPM-PUBLICATION-002.6:** When a GitHub CLI evidence-read command fails, the error shall name the failed read and its HTTP status, timeout, or transport failure.
  HTTP 429 and HTTP 403 with an explicit rate-limit signal shall use transient retry guidance; other HTTP 4xx responses shall use helper or permission repair guidance.
  The error shall distinguish command failures from missing, expired, malformed, or conflicting evidence and exclude response bodies, credentials, and signed download URLs.
  A read failure while verifying the retained intent before npm starts shall direct the maintainer to a new same-tag backfill because that path can retain a `never_started` attempt.

### REQ-RELEASE-NPM-PUBLICATION-003: Early Stable authentication checks

**Intent:** An expired or invalid npm publisher shall stop a normal Stable release before release mutations and expensive builds.

#### Acceptance criteria

- **AC-RELEASE-NPM-PUBLICATION-003.1:** Before normal Stable preparation, the release shall exercise package-specific OIDC authentication for the application and every runtime npm package.
  It shall also check the SDK publisher when that package exists.
- **AC-RELEASE-NPM-PUBLICATION-003.2:** Every required authentication check shall pass before release branch creation, PR creation, host tagging, or builds.
  One rejected package among healthy packages shall block normal Stable preparation and publication.
- **AC-RELEASE-NPM-PUBLICATION-003.3:** Dry runs, desktop validation, Nightly, and existing-tag backfills shall skip this new authentication gate.
  Their existing validation, publication, and recovery contracts shall remain effective.
- **AC-RELEASE-NPM-PUBLICATION-003.4:** Only a confirmed whole-package SDK absence shall defer its early authentication check to the existing first-publication procedure.
  This deferral shall not claim ownership, approve bootstrap, or complete SDK publication.
  Registry errors and missing runtime packages shall fail explicitly.
- **AC-RELEASE-NPM-PUBLICATION-003.5:** The gate shall use the public npm registry and the protected GitHub Actions release context.
  Tokens shall remain in process memory.
  The gate shall neither publish packages nor change channels, publisher configuration, or signing state.
- **AC-RELEASE-NPM-PUBLICATION-003.6:** The authentication result shall identify each checked or deferred package.
  Authentication errors shall provide publisher-configuration recovery guidance without exposing response credentials.
  A successful exchange shall not claim to prove direct-publish or dist-tag permissions.
- **AC-RELEASE-NPM-PUBLICATION-003.7:** A successful package-scoped exchange with a nonempty token string shall pass without response metadata.
  Missing or unexpected `token_type`, `created`, and `expires` metadata shall not block authentication.
  The result shall not claim to verify the issued token's lifetime.
  GitHub identity-token expiry validation and registry authentication rejection shall remain effective.

### REQ-RELEASE-NPM-PUBLICATION-004: Recoverable SDK upload attempts

**Intent:** A release retry can complete a delayed upload even if the first runner stopped.

#### Acceptance criteria

- **AC-RELEASE-NPM-PUBLICATION-004.1:** Before starting an SDK upload, retain an attempt record that identifies the SDK version, signed archive, and release run.
  Retain the upload outcome when the command returns.
  Treat interruption before the outcome is available as uncertain.
- **AC-RELEASE-NPM-PUBLICATION-004.2:** A rerun or Stable backfill with an accepted or uncertain attempt shall resume registry observation for the recorded version.
  An `already_public` attempt shall also resume observation.
  After it verifies the public archive against the signed receipt, it shall finish channel promotion and both public consumer checks.
  Each recovery execution shall leave the release incomplete if it cannot verify the version.
- **AC-RELEASE-NPM-PUBLICATION-004.3:** A fresh upload shall require confirmed public absence and trusted history for that signed candidate.
  An earlier attempt closes that authorization unless trusted evidence proves that npm rejected it or the upload never started.
  A new backfill may authorize an upload only when every retained attempt is `rejected` or `never_started`.
  A missing result artifact with a skipped publish step shall prove `never_started`.
  A new backfill may retry a confirmed rejection after the maintainer corrects the publisher configuration.
- **AC-RELEASE-NPM-PUBLICATION-004.4:** Retain attempt evidence for at least 30 days.
  For an absent version, missing, expired, conflicting, or unreadable history shall leave upload authorization unresolved.
  Published versions from before attempt recording shall qualify for recovery when they match the signed archive and pass public verification.

### REQ-RELEASE-NPM-PUBLICATION-005: Early attempt-evidence round trip

**Intent:** A broken attempt-evidence read shall stop a normal Stable release before the host tag and channel publication.

#### Acceptance criteria

- **AC-RELEASE-NPM-PUBLICATION-005.1:** Before normal Stable preparation, the release shall retain a probe artifact and read it back through the SDK publisher's artifact lookup and download path.
  The check shall verify the artifact ID, size, digest, and single archive entry.
- **AC-RELEASE-NPM-PUBLICATION-005.2:** A failed probe shall block release branch creation, PR creation, host tagging, builds, and publication.
  Its error shall satisfy `AC-RELEASE-NPM-PUBLICATION-002.6`.
- **AC-RELEASE-NPM-PUBLICATION-005.3:** The probe shall use the same mode rules as `AC-RELEASE-NPM-PUBLICATION-003.3`.
- **AC-RELEASE-NPM-PUBLICATION-005.4:** The probe shall contain only fixed public run identity.
  Its name shall never match SDK attempt evidence, so it cannot affect upload authorization.

## Out of scope

- Changes to SDK versions, contracts, package bytes, provenance policy, or retained evidence.
- Runtime and Nightly publication retry policies.
- New npm credentials, token fallbacks, or automatic publisher renewal.
- New scheduled monitoring or automatic workflow dispatch.
- Changes to contributor notices, Discord recovery, or platform signing policy.
- Product UI, mobile layouts, and browser tests.

## Implementation plan

- [npm publication reliability](../../../plans/npm-publication-reliability/plan.md).
- [SDK registry resilience](../../../plans/sdk-registry-resilience/plan.md).
- [Preflight response diagnostics repair](../../../plans/npm-preflight-response-diagnostics/plan.md).
- [Creation metadata compatibility repair](../../../plans/npm-preflight-created-metadata/plan.md).
- [Exchange response contract repair](../../../plans/npm-preflight-exchange-contract/plan.md).
- [SDK attempt-evidence download repair](../../../plans/sdk-evidence-download-repair/plan.md).
