---
id: "02-sign-in-result"
specification_version: 1
title: "Durable sign-in result"
status: done
wave: 2
depends_on: ["01-connection-choice"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-SSH-SETUP-002
acceptance_criteria:
  - AC-EXECUTORS-SSH-SETUP-002.1
  - AC-EXECUTORS-SSH-SETUP-002.2
  - AC-EXECUTORS-SSH-SETUP-002.3
  - AC-EXECUTORS-SSH-SETUP-002.4
system_design:
  - ../../specs/executors/system-design/ssh-setup-flow.md
---

# Task 02: Durable sign-in result

## Summary

Record the latest sign-in outcome with the connection and show it wherever its
status appears. A failure remains visible after reload.

## In scope

- `last_test` on the connection record, written by `recordProbe`.
- One test at a time for each connection.
- Server ownership of the field during metadata saves.
- Status, time, cause, and hop in the collection, page, and executor choice.
- Removal of the page-local failure map.

## Out of scope

- Test history, scheduled tests, or executor platform results.
- Database schema changes.

## Acceptance

- Success and failure survive a service restart for the same route revision.
- A client cannot set the field, and stored failures contain only stable codes.
- Edited, retrusted, and older records never show a result that does not apply.

## ASCII UI preview

Excerpt from [UI-02](plan.md#ui-02-connection-page), AC-002.1 and 002.2.

```text
| Sign-in       ! Failed 2 minutes ago                [Test SSH access] |
|               The server rejected this identity.                      |
```

Phone places the action below the result.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/sshconnections/models.go","apps/backend/internal/sshconnections/probe.go","apps/backend/internal/sshconnections/probe_result.go","apps/backend/internal/sshconnections/store.go","apps/backend/internal/sshconnections/last_test_test.go","apps/web/lib/types/http-ssh-connections.ts","apps/web/hooks/domains/settings/use-ssh-authentication.ts","apps/web/hooks/domains/settings/use-ssh-connections.ts","apps/web/hooks/domains/settings/use-ssh-connections.test.tsx","apps/web/components/settings/ssh-connections/connection-presentation.ts","apps/web/components/settings/ssh-connections/connection-presentation.test.ts","apps/web/components/settings/ssh-connections/connection-trust.tsx","apps/web/components/settings/ssh-connections/operation-feedback.tsx","apps/web/e2e/helpers/ssh-access-setup.ts","apps/web/e2e/tests/settings/ssh-access-setup.spec.ts","apps/web/e2e/tests/settings/mobile-ssh-access-setup.spec.ts","apps/backend/internal/sshconnections/service.go","apps/backend/internal/sshconnections/probe_lock.go","apps/backend/internal/sshconnections/probe_order_test.go","apps/web/components/settings/ssh-connections/connection-test-result.tsx","apps/web/components/settings/ssh-connections/connection-collection.tsx","apps/web/components/settings/ssh-connections/binding-picker.tsx","apps/web/components/settings/ssh-connections/manager-header.tsx","apps/web/components/settings/ssh-connections/access-experience.test.tsx","apps/web/e2e/helpers/ssh-verified-status.ts"],"scenarios":[{"id":"result-storage","ac":["AC-EXECUTORS-SSH-SETUP-002.3","AC-EXECUTORS-SSH-SETUP-002.4"],"owner":"02-sign-in-result","setup":"store connections with success, credential failure and no result","action":"reopen the store, submit a forged result, edit transport and change trust","expected":"valid results persist with safe codes, forged input is ignored, and changed routes have no applicable result","check":"focused Go tests","surfaces":[],"risk":"high","cadence":"early"},{"id":"overlapping-tests","ac":["AC-EXECUTORS-SSH-SETUP-002.1"],"owner":"02-sign-in-result","setup":"one connection stamp; the first test fails sign-in and a barrier delays its write","action":"start a second, successful test during the delay, then release the write; repeat with a cancelled waiter and with a changed stamp","expected":"the second sign-in starts after the first write and its success remains; the cancelled waiter records nothing; the changed stamp conflicts","check":"Go race test with explicit barriers","surfaces":[]},{"id":"result-ui","ac":["AC-EXECUTORS-SSH-SETUP-002.1","AC-EXECUTORS-SSH-SETUP-002.2"],"owner":"02-sign-in-result","setup":"serve a connection with a current failed result","action":"open the collection and page, reload, then retry successfully","expected":"the cause and time remain after reload and success replaces them","check":"managed Playwright","surfaces":["desktop/failed","desktop/verified","phone/failed","phone/verified"]}]}
```

## Verification

The main risk is showing an old success for changed settings. Test transport,
trust, and bastion revisions.

```bash
(cd apps/backend && go test -trimpath -race -run 'Test(LastTest|Overlapping|Probe|Observe|Connection)' ./internal/sshconnections)
(cd apps/web && pnpm exec vitest run components/settings/ssh-connections hooks/domains/settings/use-ssh-connections.test.tsx)
(cd apps/web && pnpm e2e:run --host --project chromium tests/settings/ssh-access-setup.spec.ts)
(cd apps/web && pnpm e2e:run --host --project mobile-chrome tests/settings/mobile-ssh-access-setup.spec.ts)
```

## Files likely touched

- The scenario inputs above.
- `apps/web/components/settings/ssh-connections/connection-collection.tsx`.
- `apps/web/src/locales/*/settings.json`.

## Dependencies

- Task 01 supplies the shared next-step projection.

## Risks

- `recordProbe` runs after cancellation with its own deadline. Keep the result
  in that transaction so status and result cannot disagree.

## Parallelism

`sequential`

## Inputs

- Design section Sign-in result.
- `probe_test.go` for service and store fixtures.

## Results


Focused Go race checks and 135 frontend tests pass. The final affected browser runs pass 16 desktop and 9 phone checks, including stored rejection, reload, successful retry and reload. Overlapping tests serialize admission through durable writes; cancelled waiters and changed routes do not overwrite results.

```json
[{"id":"result-storage","attempt":1,"revision":"8999931fd77f580b8f8fae75fd9012e868e2348c+dirty","digest":"71c97578dcb1d756251cb77741caeb5109cd256ea1e18ce7011f9a843ff68510","observed":"Missing last_test regressions failed before implementation. Safe failure and success persist after service restart, client input cannot forge them, and transport edits make prior evidence stale.","evidence":[".cache/upgrade/ssh-setup-proof/result-go.log"],"review":{},"sha256":{".cache/upgrade/ssh-setup-proof/result-go.log":"e68b24b133bfaa288d01088cff7696187e3caed57ea2435767871c7f08eba490"},"verdict":"pass"},{"id":"overlapping-tests","attempt":1,"revision":"8999931fd77f580b8f8fae75fd9012e868e2348c+dirty","digest":"71c97578dcb1d756251cb77741caeb5109cd256ea1e18ce7011f9a843ff68510","observed":"Concurrent sign-in initially succeeded while its predecessor was blocked. Race checks now prove cancelled admission records nothing, a delayed failure write cannot replace later success, and a waiting request conflicts after a route edit.","evidence":[".cache/upgrade/ssh-setup-proof/result-go.log"],"review":{},"sha256":{".cache/upgrade/ssh-setup-proof/result-go.log":"e68b24b133bfaa288d01088cff7696187e3caed57ea2435767871c7f08eba490"},"verdict":"pass"},{"id":"result-ui","attempt":1,"revision":"8999931fd77f580b8f8fae75fd9012e868e2348c+dirty","digest":"71c97578dcb1d756251cb77741caeb5109cd256ea1e18ce7011f9a843ff68510","observed":"124 frontend tests, typecheck, lint and i18n checks pass. 22 desktop and 10 phone browser checks pass, including failure reload, success retry and reload.","evidence":[".cache/upgrade/ssh-setup-proof/result-web.log",".cache/upgrade/ssh-setup-proof/result-typecheck.log",".cache/upgrade/ssh-setup-proof/result-lint.log",".cache/upgrade/ssh-setup-proof/result-i18n.log",".cache/upgrade/ssh-setup-proof/result-desktop/browser.log",".cache/upgrade/ssh-setup-proof/result-phone/browser.log"],"review":{"desktop/failed":{"capture":".cache/upgrade/ssh-setup-proof/result-desktop/stored-result-failed.png","simplicity_verdict":"pass","simplicity":"Stored status, cause and timestamp remain beside the retry action across reload.","visual_verdict":"pass","visual":"Feedback wraps cleanly with readable labels and full-width phone controls; no horizontal overflow."},"desktop/verified":{"capture":".cache/upgrade/ssh-setup-proof/result-desktop/stored-result-verified.png","simplicity_verdict":"pass","simplicity":"Stored status, cause and timestamp remain beside the retry action across reload.","visual_verdict":"pass","visual":"Feedback wraps cleanly with readable labels and full-width phone controls; no horizontal overflow."},"phone/failed":{"capture":".cache/upgrade/ssh-setup-proof/result-phone/stored-result-failed.png","simplicity_verdict":"pass","simplicity":"Stored status, cause and timestamp remain beside the retry action across reload.","visual_verdict":"pass","visual":"Feedback wraps cleanly with readable labels and full-width phone controls; no horizontal overflow."},"phone/verified":{"capture":".cache/upgrade/ssh-setup-proof/result-phone/stored-result-verified.png","simplicity_verdict":"pass","simplicity":"Stored status, cause and timestamp remain beside the retry action across reload.","visual_verdict":"pass","visual":"Feedback wraps cleanly with readable labels and full-width phone controls; no horizontal overflow."}},"sha256":{".cache/upgrade/ssh-setup-proof/result-web.log":"635616bffa96305a9f5e7fcf095daa0fee55d635585b2b89e025a59d7cfb6f1e",".cache/upgrade/ssh-setup-proof/result-phone/stored-result-failed.png":"36a4b746ed2141e980fda8536168705bf54913a29190363eae85ce4b39f2dbdc",".cache/upgrade/ssh-setup-proof/result-typecheck.log":"80b0639ccb756d4cbd083e22ed97e5da31e2d46804f318cce35b6ecffd09c699",".cache/upgrade/ssh-setup-proof/result-desktop/browser.log":"e52e2813f9dd27274a267cecd53ebe4d9d842b5c3defb5c0cb56207f9db0617f",".cache/upgrade/ssh-setup-proof/result-lint.log":"05ea8d51bc1ac496f59d9f1b9d2a146577fa388010642ca580d1a047a2c9b5d1",".cache/upgrade/ssh-setup-proof/result-desktop/stored-result-failed.png":"2789423a60fa9da37f5f87617b7a5fe1cd4e94dcbce90d4db6a82516443b9405",".cache/upgrade/ssh-setup-proof/result-i18n.log":"cfd63d525992279aab59d73b11bf3dd2308b8acdc618cbf9090866e1fbe6e52d",".cache/upgrade/ssh-setup-proof/result-desktop/stored-result-verified.png":"a3f46ece09cbb89d5b9ec4355a7702814f374bd7d82132941285213b5e5afe75",".cache/upgrade/ssh-setup-proof/result-phone/stored-result-verified.png":"26beda1ede8ef7df89e655b1256fef0c18f5c800c4797387cca0942a614cea7c",".cache/upgrade/ssh-setup-proof/result-phone/browser.log":"8c4131208ec642e2bbfcd221da41325b601ce42df204f3a4ac02e73e756d15d8"},"verdict":"pass"},{"id":"result-storage","attempt":2,"revision":"8999931fd77f580b8f8fae75fd9012e868e2348c+dirty","digest":"25960230329864c3fb5c3315dbe5ba6f95a861a67aa003f1ac19a710b44a3081","observed":"Focused Go race checks and 135 frontend tests pass. The final affected browser runs pass 16 desktop and 9 phone checks, including stored rejection, reload, successful retry and reload. Overlapping tests serialize admission through durable writes; cancelled waiters and changed routes do not overwrite results.","evidence":[".cache/upgrade/ssh-setup-proof/layout-unit.log",".cache/upgrade/ssh-setup-proof/layout-typecheck.log",".cache/upgrade/ssh-setup-proof/layout-lint.log",".cache/upgrade/ssh-setup-proof/layout-i18n.log",".cache/upgrade/ssh-setup-proof/layout-ratchet.log",".cache/upgrade/ssh-setup-proof/layout-result-go.log",".cache/upgrade/ssh-setup-proof/layout-final-desktop/browser.log",".cache/upgrade/ssh-setup-proof/layout-final-phone/browser.log"],"review":{},"verdict":"pass","resolution":"Refreshed affected component and browser evidence after page composition and test fixture corrections.","sha256":{".cache/upgrade/ssh-setup-proof/layout-unit.log":"2d712438bf4f695ff3eda92bae87d70f92f392beef3f47be297b87dd23237248",".cache/upgrade/ssh-setup-proof/layout-lint.log":"5745a06b21b3ac22f212b2d1e82212bb02b3dc6398ef0306e74a495533acf1ea",".cache/upgrade/ssh-setup-proof/layout-typecheck.log":"21de4e99431b171314f334033bafca68fb74d54894a89bd08b8d0bc7b388f74d",".cache/upgrade/ssh-setup-proof/layout-final-phone/browser.log":"79cc0fb16d2fd8a721e4681025145d14de22e015d72b08a6add2b20644c41e6c",".cache/upgrade/ssh-setup-proof/layout-ratchet.log":"5b773147dbf1360ca9416b88803a71a8257e9740518f51d6d0673479eca1813c",".cache/upgrade/ssh-setup-proof/layout-i18n.log":"59094be755901240194260db02379b4fe0596c2f8ce4ca43dbd31ebc05992b2b",".cache/upgrade/ssh-setup-proof/layout-result-go.log":"b6f8c05694d3bf13eef913d4309ed41307f0d716d6d7ab9dad0a19d43ad63267",".cache/upgrade/ssh-setup-proof/layout-final-desktop/browser.log":"a8e3af0c8abe07bf3161b866bccb1c84739c6e4f9afe80dc6c69b3d99d1b760a"}},{"id":"overlapping-tests","attempt":2,"revision":"8999931fd77f580b8f8fae75fd9012e868e2348c+dirty","digest":"25960230329864c3fb5c3315dbe5ba6f95a861a67aa003f1ac19a710b44a3081","observed":"Focused Go race checks and 135 frontend tests pass. The final affected browser runs pass 16 desktop and 9 phone checks, including stored rejection, reload, successful retry and reload. Overlapping tests serialize admission through durable writes; cancelled waiters and changed routes do not overwrite results.","evidence":[".cache/upgrade/ssh-setup-proof/layout-unit.log",".cache/upgrade/ssh-setup-proof/layout-typecheck.log",".cache/upgrade/ssh-setup-proof/layout-lint.log",".cache/upgrade/ssh-setup-proof/layout-i18n.log",".cache/upgrade/ssh-setup-proof/layout-ratchet.log",".cache/upgrade/ssh-setup-proof/layout-result-go.log",".cache/upgrade/ssh-setup-proof/layout-final-desktop/browser.log",".cache/upgrade/ssh-setup-proof/layout-final-phone/browser.log"],"review":{},"verdict":"pass","resolution":"Refreshed affected component and browser evidence after page composition and test fixture corrections.","sha256":{".cache/upgrade/ssh-setup-proof/layout-unit.log":"2d712438bf4f695ff3eda92bae87d70f92f392beef3f47be297b87dd23237248",".cache/upgrade/ssh-setup-proof/layout-lint.log":"5745a06b21b3ac22f212b2d1e82212bb02b3dc6398ef0306e74a495533acf1ea",".cache/upgrade/ssh-setup-proof/layout-typecheck.log":"21de4e99431b171314f334033bafca68fb74d54894a89bd08b8d0bc7b388f74d",".cache/upgrade/ssh-setup-proof/layout-final-phone/browser.log":"79cc0fb16d2fd8a721e4681025145d14de22e015d72b08a6add2b20644c41e6c",".cache/upgrade/ssh-setup-proof/layout-ratchet.log":"5b773147dbf1360ca9416b88803a71a8257e9740518f51d6d0673479eca1813c",".cache/upgrade/ssh-setup-proof/layout-i18n.log":"59094be755901240194260db02379b4fe0596c2f8ce4ca43dbd31ebc05992b2b",".cache/upgrade/ssh-setup-proof/layout-result-go.log":"b6f8c05694d3bf13eef913d4309ed41307f0d716d6d7ab9dad0a19d43ad63267",".cache/upgrade/ssh-setup-proof/layout-final-desktop/browser.log":"a8e3af0c8abe07bf3161b866bccb1c84739c6e4f9afe80dc6c69b3d99d1b760a"}},{"id":"result-ui","attempt":2,"revision":"8999931fd77f580b8f8fae75fd9012e868e2348c+dirty","digest":"25960230329864c3fb5c3315dbe5ba6f95a861a67aa003f1ac19a710b44a3081","observed":"Focused Go race checks and 135 frontend tests pass. The final affected browser runs pass 16 desktop and 9 phone checks, including stored rejection, reload, successful retry and reload. Overlapping tests serialize admission through durable writes; cancelled waiters and changed routes do not overwrite results.","evidence":[".cache/upgrade/ssh-setup-proof/layout-unit.log",".cache/upgrade/ssh-setup-proof/layout-typecheck.log",".cache/upgrade/ssh-setup-proof/layout-lint.log",".cache/upgrade/ssh-setup-proof/layout-i18n.log",".cache/upgrade/ssh-setup-proof/layout-ratchet.log",".cache/upgrade/ssh-setup-proof/layout-result-go.log",".cache/upgrade/ssh-setup-proof/layout-final-desktop/browser.log",".cache/upgrade/ssh-setup-proof/layout-final-phone/browser.log"],"review":{"desktop/failed":{"capture":".cache/upgrade/ssh-setup-proof/layout-final-desktop/captures/settings-ssh-access-setup--4cacd-reload-and-successful-retry-chromium/stored-result-failed.png","simplicity_verdict":"pass","simplicity":"The last completed sign-in result and timestamp stay beside retry and survive reload.","visual_verdict":"pass","visual":"Feedback wraps inside its Access row; only the actionable failed state emphasizes retry, with touch-sized controls on phone."},"desktop/verified":{"capture":".cache/upgrade/ssh-setup-proof/layout-final-desktop/captures/settings-ssh-access-setup--4cacd-reload-and-successful-retry-chromium/stored-result-verified.png","simplicity_verdict":"pass","simplicity":"The last completed sign-in result and timestamp stay beside retry and survive reload.","visual_verdict":"pass","visual":"Feedback wraps inside its Access row; only the actionable failed state emphasizes retry, with touch-sized controls on phone."},"phone/failed":{"capture":".cache/upgrade/ssh-setup-proof/layout-final-phone/captures/settings-mobile-ssh-access-00103-reload-and-successful-retry-mobile-chrome/stored-result-failed.png","simplicity_verdict":"pass","simplicity":"The last completed sign-in result and timestamp stay beside retry and survive reload.","visual_verdict":"pass","visual":"Feedback wraps inside its Access row; only the actionable failed state emphasizes retry, with touch-sized controls on phone."},"phone/verified":{"capture":".cache/upgrade/ssh-setup-proof/layout-final-phone/captures/settings-mobile-ssh-access-00103-reload-and-successful-retry-mobile-chrome/stored-result-verified.png","simplicity_verdict":"pass","simplicity":"The last completed sign-in result and timestamp stay beside retry and survive reload.","visual_verdict":"pass","visual":"Feedback wraps inside its Access row; only the actionable failed state emphasizes retry, with touch-sized controls on phone."}},"verdict":"pass","resolution":"Refreshed affected component and browser evidence after page composition and test fixture corrections.","sha256":{".cache/upgrade/ssh-setup-proof/layout-unit.log":"2d712438bf4f695ff3eda92bae87d70f92f392beef3f47be297b87dd23237248",".cache/upgrade/ssh-setup-proof/layout-lint.log":"5745a06b21b3ac22f212b2d1e82212bb02b3dc6398ef0306e74a495533acf1ea",".cache/upgrade/ssh-setup-proof/layout-final-phone/captures/settings-mobile-ssh-access-00103-reload-and-successful-retry-mobile-chrome/stored-result-verified.png":"e21717e268ff2f84cc1107cbdb530a2c61ceab042c8c6621fd58876ab2ce43b6",".cache/upgrade/ssh-setup-proof/layout-typecheck.log":"21de4e99431b171314f334033bafca68fb74d54894a89bd08b8d0bc7b388f74d",".cache/upgrade/ssh-setup-proof/layout-final-phone/browser.log":"79cc0fb16d2fd8a721e4681025145d14de22e015d72b08a6add2b20644c41e6c",".cache/upgrade/ssh-setup-proof/layout-ratchet.log":"5b773147dbf1360ca9416b88803a71a8257e9740518f51d6d0673479eca1813c",".cache/upgrade/ssh-setup-proof/layout-i18n.log":"59094be755901240194260db02379b4fe0596c2f8ce4ca43dbd31ebc05992b2b",".cache/upgrade/ssh-setup-proof/layout-result-go.log":"b6f8c05694d3bf13eef913d4309ed41307f0d716d6d7ab9dad0a19d43ad63267",".cache/upgrade/ssh-setup-proof/layout-final-desktop/browser.log":"a8e3af0c8abe07bf3161b866bccb1c84739c6e4f9afe80dc6c69b3d99d1b760a",".cache/upgrade/ssh-setup-proof/layout-final-desktop/captures/settings-ssh-access-setup--4cacd-reload-and-successful-retry-chromium/stored-result-failed.png":"1564aa9694a51b65548f08fbba04320f4948ecc37d8934d94b6c112b7e255111",".cache/upgrade/ssh-setup-proof/layout-final-desktop/captures/settings-ssh-access-setup--4cacd-reload-and-successful-retry-chromium/stored-result-verified.png":"645406455be7c59660c8056399d45fba1766b25f24ca71c58f6ae1ff59d55654",".cache/upgrade/ssh-setup-proof/layout-final-phone/captures/settings-mobile-ssh-access-00103-reload-and-successful-retry-mobile-chrome/stored-result-failed.png":"ad8784780b4dc2ab36eb48829fa772377062513ab4ee6556ef58e31bf79a038f"}}]
```
