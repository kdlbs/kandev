---
id: "04-setup-journey"
specification_version: 1
title: "Integrated setup journey"
status: done
wave: 4
depends_on: ["01-connection-choice", "02-sign-in-result", "03-page-composition"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-SSH-SETUP-001
  - REQ-EXECUTORS-SSH-SETUP-002
acceptance_criteria:
  - AC-EXECUTORS-SSH-SETUP-001.2
  - AC-EXECUTORS-SSH-SETUP-001.4
  - AC-EXECUTORS-SSH-SETUP-002.1
  - AC-EXECUTORS-SSH-SETUP-002.2
system_design:
  - ../../specs/executors/system-design/ssh-setup-flow.md
---

# Task 04: Integrated setup journey

## Summary

Prove both test actions against a real SSH server: Test SSH access on the saved
connection page, and Test executor from an untested connection to a saved executor.
Update the public setup guide to match.

## In scope

- Replace the old assertion that hides unready connections.
- Real sign-in rejection, reload, and retry from the connection page.
- Real sign-in success and rejection from executor setup.
- Public documentation for the revised flow.

## Out of scope

- New product behavior. Return defects to their owning task.
- Windows server validation and diagnosis of the user's own connection.

## Acceptance

- A trusted, untested connection becomes a saved SSH executor through one test.
- Test SSH access on the connection page shows a real result, keeps it after
  reload, and replaces it on retry.
- The server refuses an executor bound to a connection with a rejected sign-in.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/sshconnections/last_test_test.go","apps/backend/internal/sshconnections/models.go","apps/backend/internal/sshconnections/probe.go","apps/backend/internal/sshconnections/probe_result.go","apps/backend/internal/sshconnections/store.go","apps/web/components/settings/ssh-connections/access-flow.test.tsx","apps/web/components/settings/ssh-connections/connection-access-layout.tsx","apps/web/components/settings/ssh-connections/connection-access.tsx","apps/web/components/settings/ssh-connections/connection-details.test.tsx","apps/web/components/settings/ssh-connections/connection-details.tsx","apps/web/components/settings/ssh-connections/connection-fields.tsx","apps/web/components/settings/ssh-connections/connection-presentation.test.ts","apps/web/components/settings/ssh-connections/connection-presentation.ts","apps/web/components/settings/ssh-connections/connection-trust.tsx","apps/web/components/settings/ssh-connections/identity-details.tsx","apps/web/components/settings/ssh-connections/identity-form.test.tsx","apps/web/components/settings/ssh-connections/identity-form.tsx","apps/web/components/settings/ssh-connections/managed-binding.test.tsx","apps/web/components/settings/ssh-connections/managed-binding.tsx","apps/web/components/settings/ssh-connections/operation-feedback.tsx","apps/web/components/settings/ssh-connections/picker.tsx","apps/web/components/settings/ssh-connections/prerequisite-panel.test.tsx","apps/web/components/settings/ssh-connections/prerequisite-panel.tsx","apps/web/components/settings/ssh-connections/use-manager-navigation.ts","apps/web/components/settings/ssh-identity-file-field.test.tsx","apps/web/components/settings/ssh-identity-file-field.tsx","apps/web/e2e/fixtures/ssh-test-base.ts","apps/web/e2e/helpers/ssh-access-setup.ts","apps/web/e2e/helpers/ssh-context-setup.ts","apps/web/e2e/helpers/ssh-managed-fixture.ts","apps/web/e2e/helpers/ssh-management-layout.ts","apps/web/e2e/pages/SSHSettingsPage.ts","apps/web/e2e/tests/settings/executor-agent-config.spec.ts","apps/web/e2e/tests/settings/mobile-ssh-access-setup.spec.ts","apps/web/e2e/tests/settings/mobile-ssh-connections.spec.ts","apps/web/e2e/tests/settings/mobile-ssh-management-layout.spec.ts","apps/web/e2e/tests/settings/ssh-access-setup.spec.ts","apps/web/e2e/tests/settings/ssh-connections.spec.ts","apps/web/e2e/tests/settings/ssh-management-layout.spec.ts","apps/web/e2e/tests/ssh/trust-gate.spec.ts","apps/web/hooks/domains/settings/use-ssh-authentication.ts","apps/web/hooks/domains/settings/use-ssh-connections.test.tsx","apps/web/hooks/domains/settings/use-ssh-connections.ts","apps/web/lib/types/http-ssh-connections.ts","apps/web/src/locales/en/settings.json","docs/public/ssh-connection-manager.md","apps/web/components/settings/ssh-connections/binding-picker.tsx","apps/web/e2e/tests/ssh/connection-form.spec.ts","apps/web/hooks/domains/settings/use-ssh-connection-draft.ts","apps/web/hooks/domains/settings/use-ssh-connection-draft.test.tsx","apps/web/e2e/helpers/ssh-connection-choice.ts","apps/backend/internal/sshconnections/service.go","apps/backend/internal/sshconnections/probe_lock.go","apps/backend/internal/sshconnections/probe_order_test.go","apps/web/components/settings/ssh-connections/connection-test-result.tsx","apps/web/components/settings/ssh-connections/connection-collection.tsx","apps/web/components/settings/ssh-connections/manager-header.tsx","apps/web/components/settings/ssh-connections/access-experience.test.tsx","apps/web/hooks/domains/settings/use-ssh-identity-files.ts","apps/web/e2e/helpers/ssh-setup-forms.ts","apps/web/e2e/helpers/ssh-trust-review.ts","apps/web/e2e/helpers/ssh-diagnostics.ts","apps/web/src/locales/ja/settings.json","apps/web/src/locales/pseudo/settings.json","apps/web/src/locales/zh-cn/settings.json","apps/web/src/locales/pt-pt/settings.json","apps/web/src/locales/zh-tw/settings.json","apps/web/src/locales/ko/settings.json","apps/web/src/locales/fr/settings.json","apps/web/src/locales/zh-hk/settings.json","apps/web/e2e/helpers/ssh-verified-status.ts","docs/public/executors.md","apps/web/e2e/helpers/ssh.ts","apps/web/e2e/fixtures/ssh-image.ts"],"scenarios":[{"id":"connection-page-test","ac":["AC-EXECUTORS-SSH-SETUP-002.1","AC-EXECUTORS-SSH-SETUP-002.2"],"owner":"04-setup-journey","setup":"disposable SSH server and a trusted, untested saved connection whose key the server does not accept yet","action":"open the saved connection page, select Test SSH access, reload, authorize the key on the server, then retry from the same page","expected":"the page shows the rejection and time after the click and after reload; the retry replaces it with a verified result that also survives reload; the stored route agrees each time","check":"containers Playwright project using the page control, not the API helper","surfaces":["desktop/connection-page"],"cadence":"integrated","prerequisites":["Docker daemon for the disposable SSH server"]},{"id":"setup-journey","ac":["AC-EXECUTORS-SSH-SETUP-001.2","AC-EXECUTORS-SSH-SETUP-001.4","AC-EXECUTORS-SSH-SETUP-002.1","AC-EXECUTORS-SSH-SETUP-002.2"],"owner":"04-setup-journey","setup":"disposable SSH server with trusted, untested connections using accepted and rejected keys","action":"test each from executor setup, reload after rejection, attempt a direct bind, then save the accepted one","expected":"rejection persists and binding is refused; the accepted connection is verified and its executor is readable after reload","check":"containers Playwright project","surfaces":["desktop/journey"],"cadence":"integrated","prerequisites":["Docker daemon for the disposable SSH server"]}]}
```

## Verification

The main risk is a browser flow that passes with mocked responses but fails the
server's verification rule. This check uses real authentication. The current
`trust-gate.spec.ts` tests access through an API helper, so it does not cover the
page action. Click the control in the new scenario.

```bash
(cd apps/web && pnpm e2e:run --project containers tests/ssh/trust-gate.spec.ts tests/ssh/connection-form.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/web/e2e/tests/ssh/trust-gate.spec.ts`
- `docs/public/ssh-connection-manager.md`

## Dependencies

- Tasks 01, 02, and 03.

## Risks

- Without Docker this task remains open. Mocked checks do not replace it.

## Parallelism

`sequential`

## Inputs

- Existing real-SSH fixtures in `ssh-test-base.ts`.

## Results

Four real SSH browser journeys pass. The connection-page control persists rejected sign-in and timestamp through reload; authorization and retry replace that result with verified success. Executor setup rejects an invalid binding, verifies an untested accepted connection and persists its saved executor through reload. The initial fixture failure was reproduced with OpenSSH: the Docker VM could not see the generated key bind mount. Copying that public key into the disposable container before startup corrected the fixture; no product authentication bypass was added. Public guides and specification validation pass. Native Windows and the user’s original symptom remain unproven.

```json
[{"id":"connection-page-test","attempt":1,"revision":"8999931fd77f580b8f8fae75fd9012e868e2348c+dirty","digest":"cd10244b4c8ce29a2a16a4556cee192c607229c604eb6e2fce4af30122a22a3e","observed":"Four real SSH browser journeys pass. The connection-page control persists rejected sign-in and timestamp through reload; authorization and retry replace that result with verified success. Executor setup rejects an invalid binding, verifies an untested accepted connection and persists its saved executor through reload.","evidence":[".cache/upgrade/ssh-setup-proof/real-journey/browser.log"],"verdict":"pass","review":{"desktop/connection-page":{"capture":".cache/upgrade/ssh-setup-proof/real-journey/captures/ssh-trust-gate-connection--b35bb-aces-it-after-authorization-containers/real-sign-in-rejected.png","simplicity_verdict":"pass","simplicity":"One test action reports a specific cause and supports retry without leaving the saved connection. Executor setup uses the same durable state.","visual_verdict":"pass","visual":"Reviewed the real rejection and saved-executor captures. Labels, cause, timestamp and controls remain readable in their owning rows; the settings shell remains the page scroller."}},"sha256":{".cache/upgrade/ssh-setup-proof/real-journey/browser.log":"18f210f4165dc87133071f99e9b935bd174f91e63de13e72febd5cd6d891807e",".cache/upgrade/ssh-setup-proof/real-journey/captures/ssh-trust-gate-connection--b35bb-aces-it-after-authorization-containers/real-sign-in-rejected.png":"b49db2a9f1e3bc4290b1629b526469db51b34fb5fdaf1fd5585a9b5ed2881e09"}},{"id":"setup-journey","attempt":1,"revision":"8999931fd77f580b8f8fae75fd9012e868e2348c+dirty","digest":"cd10244b4c8ce29a2a16a4556cee192c607229c604eb6e2fce4af30122a22a3e","observed":"Four real SSH browser journeys pass. The connection-page control persists rejected sign-in and timestamp through reload; authorization and retry replace that result with verified success. Executor setup rejects an invalid binding, verifies an untested accepted connection and persists its saved executor through reload.","evidence":[".cache/upgrade/ssh-setup-proof/real-journey/browser.log"],"verdict":"pass","review":{"desktop/journey":{"capture":".cache/upgrade/ssh-setup-proof/real-journey/captures/ssh-trust-gate-executor-se-d6570--refuses-a-rejected-binding-containers/real-executor-saved.png","simplicity_verdict":"pass","simplicity":"One test action reports a specific cause and supports retry without leaving the saved connection. Executor setup uses the same durable state.","visual_verdict":"pass","visual":"Reviewed the real rejection and saved-executor captures. Labels, cause, timestamp and controls remain readable in their owning rows; the settings shell remains the page scroller."}},"sha256":{".cache/upgrade/ssh-setup-proof/real-journey/browser.log":"18f210f4165dc87133071f99e9b935bd174f91e63de13e72febd5cd6d891807e",".cache/upgrade/ssh-setup-proof/real-journey/captures/ssh-trust-gate-executor-se-d6570--refuses-a-rejected-binding-containers/real-executor-saved.png":"30e403ff60bc157e0dc0d09a0becf268574b796ba4d30771b2a4b9c78a995ee0"}},{"id":"connection-page-test","attempt":2,"revision":"8999931fd77f580b8f8fae75fd9012e868e2348c+dirty","digest":"62e47ca6794cad15b14e9f14cdb16714654e8c9d16adeb9137914d3ac3d35aa0","observed":"Four real SSH browser journeys pass. The connection-page control persists rejected sign-in and timestamp through reload; authorization and retry replace that result with verified success. Executor setup rejects an invalid binding, verifies an untested accepted connection and persists its saved executor through reload.","evidence":[".cache/upgrade/ssh-setup-proof/real-journey-refresh/browser.log"],"verdict":"pass","review":{"desktop/connection-page":{"capture":".cache/upgrade/ssh-setup-proof/real-journey-refresh/captures/ssh-trust-gate-connection--b35bb-aces-it-after-authorization-containers/real-sign-in-rejected.png","simplicity_verdict":"pass","simplicity":"One test action reports a specific cause and supports retry without leaving the saved connection. Executor setup uses the same durable state.","visual_verdict":"pass","visual":"Reviewed the real rejection and saved-executor captures. Labels, cause, timestamp and controls remain readable in their owning rows; the settings shell remains the page scroller."}},"sha256":{".cache/upgrade/ssh-setup-proof/real-journey-refresh/browser.log":"ca60e452eb580aecb2f78d659455481064dd5f0a306fb13525fd83d3bd2178ec",".cache/upgrade/ssh-setup-proof/real-journey-refresh/captures/ssh-trust-gate-connection--b35bb-aces-it-after-authorization-containers/real-sign-in-rejected.png":"048e1ed86b234069ef2e75ce7baab238fce9c0617f18815ec8bd2ece261fa9e7"},"resolution":"Reran the four managed browser tests after the shared executor documentation and workspace changes. The running backend and frontend were freshly built."},{"id":"setup-journey","attempt":2,"revision":"8999931fd77f580b8f8fae75fd9012e868e2348c+dirty","digest":"62e47ca6794cad15b14e9f14cdb16714654e8c9d16adeb9137914d3ac3d35aa0","observed":"Four real SSH browser journeys pass. The connection-page control persists rejected sign-in and timestamp through reload; authorization and retry replace that result with verified success. Executor setup rejects an invalid binding, verifies an untested accepted connection and persists its saved executor through reload.","evidence":[".cache/upgrade/ssh-setup-proof/real-journey-refresh/browser.log"],"verdict":"pass","review":{"desktop/journey":{"capture":".cache/upgrade/ssh-setup-proof/real-journey-refresh/captures/ssh-trust-gate-executor-se-d6570--refuses-a-rejected-binding-containers/real-executor-saved.png","simplicity_verdict":"pass","simplicity":"One test action reports a specific cause and supports retry without leaving the saved connection. Executor setup uses the same durable state.","visual_verdict":"pass","visual":"Reviewed the real rejection and saved-executor captures. Labels, cause, timestamp and controls remain readable in their owning rows; the settings shell remains the page scroller."}},"sha256":{".cache/upgrade/ssh-setup-proof/real-journey-refresh/browser.log":"ca60e452eb580aecb2f78d659455481064dd5f0a306fb13525fd83d3bd2178ec",".cache/upgrade/ssh-setup-proof/real-journey-refresh/captures/ssh-trust-gate-executor-se-d6570--refuses-a-rejected-binding-containers/real-executor-saved.png":"524d5ae1a677cc7ac84fd2320c923022bb462471c92e8ae643a7760b60d88c24"},"resolution":"Reran the four managed browser tests after the shared executor documentation and workspace changes. The running backend and frontend were freshly built."}]
```
