---
id: "03-page-composition"
specification_version: 1
title: "Setup page composition"
status: done
wave: 3
depends_on: ["02-sign-in-result"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-SSH-SETUP-003
acceptance_criteria:
  - AC-EXECUTORS-SSH-SETUP-003.1
  - AC-EXECUTORS-SSH-SETUP-003.2
  - AC-EXECUTORS-SSH-SETUP-003.3
  - AC-EXECUTORS-SSH-SETUP-003.4
  - AC-EXECUTORS-SSH-SETUP-003.5
  - AC-EXECUTORS-SSH-SETUP-003.6
system_design:
  - ../../specs/executors/system-design/ssh-setup-flow.md
---

# Task 03: Setup page composition

## Summary

Give the connection page one Access section and compact both creation forms.
Guidance matches the selected identity source, and disabled actions explain
themselves.

## In scope

- Access rows with one primary action.
- Responsive connection fields and the after-save explanation.
- Source-specific identity copy and backend key discovery.
- New connection from an identity, with that identity preselected.

## Out of scope

- Trust, enrollment, custody, and discovery endpoint behavior.
- Changes to shared Settings primitives.

## Acceptance

- Each connection state shows its status and at most one primary action.
- Key-file creation submits an absolute path and retains manual entry when
  discovery fails.
- Forms and rows fit at 390, 767, 768, 1280, and 1920px, including pseudo-locale.

## ASCII UI preview

Full views: [UI-02](plan.md#ui-02-connection-page),
[UI-03](plan.md#ui-03-new-connection), and
[UI-04](plan.md#ui-04-new-identity-with-a-key-file). AC-003.1 to 003.5.

```text
Access
| Sign-in       Not tested                            [Test SSH access] |
| Server key    Trusted   SHA256:mk6hHOKha6Gg9ZW...  [Inspect host key] |
| Local checks  Address, trust, and key on Kandev's side  [Check setup] |

Name [                      ]     Identity [ Select an identity   v ]
Host [               ] Port [22]  SSH user [                        ]
Next: save, verify the server key, then test sign-in.
```

Phone uses one column with full-width row actions.

## Scenarios

```json
{"version":1,"inputs":["apps/web/components/settings/ssh-connections/connection-access-layout.tsx","apps/web/components/settings/ssh-connections/connection-access.tsx","apps/web/components/settings/ssh-connections/connection-trust.tsx","apps/web/components/settings/ssh-connections/prerequisite-panel.tsx","apps/web/components/settings/ssh-connections/prerequisite-panel.test.tsx","apps/web/components/settings/ssh-connections/access-flow.test.tsx","apps/web/components/settings/ssh-connections/connection-details.tsx","apps/web/components/settings/ssh-connections/connection-details.test.tsx","apps/web/components/settings/ssh-connections/connection-fields.tsx","apps/web/components/settings/ssh-connections/identity-form.tsx","apps/web/components/settings/ssh-connections/identity-form.test.tsx","apps/web/components/settings/ssh-connections/identity-details.tsx","apps/web/components/settings/ssh-connections/use-manager-navigation.ts","apps/web/components/settings/ssh-identity-file-field.tsx","apps/web/components/settings/ssh-identity-file-field.test.tsx","apps/web/e2e/helpers/ssh-management-layout.ts","apps/web/e2e/tests/settings/ssh-management-layout.spec.ts","apps/web/e2e/tests/settings/mobile-ssh-management-layout.spec.ts","apps/web/hooks/domains/settings/use-ssh-identity-files.ts","apps/web/e2e/helpers/ssh-setup-forms.ts","apps/web/e2e/helpers/ssh-trust-review.ts","apps/web/e2e/helpers/ssh-diagnostics.ts","apps/web/components/settings/ssh-connections/operation-feedback.tsx","apps/web/components/settings/ssh-connections/connection-test-result.tsx","apps/web/src/locales/ja/settings.json","apps/web/src/locales/pseudo/settings.json","apps/web/src/locales/zh-cn/settings.json","apps/web/src/locales/pt-pt/settings.json","apps/web/src/locales/zh-tw/settings.json","apps/web/src/locales/ko/settings.json","apps/web/src/locales/fr/settings.json","apps/web/src/locales/en/settings.json","apps/web/src/locales/zh-hk/settings.json","apps/web/e2e/helpers/ssh-verified-status.ts"],"scenarios":[{"id":"form-logic","ac":["AC-EXECUTORS-SSH-SETUP-003.4","AC-EXECUTORS-SSH-SETUP-003.5"],"owner":"03-page-composition","setup":"mock discovered, encrypted and unavailable backend keys","action":"switch identity sources, choose a key and enter a manual path","expected":"guidance matches the source, an absolute path is submitted, encrypted keys are disabled, and disabled actions explain why","check":"Vitest component tests","surfaces":[]},{"id":"page-layout","ac":["AC-EXECUTORS-SSH-SETUP-003.1","AC-EXECUTORS-SSH-SETUP-003.2","AC-EXECUTORS-SSH-SETUP-003.3","AC-EXECUTORS-SSH-SETUP-003.6"],"owner":"03-page-composition","setup":"serve untrusted, untested, failed and verified connections","action":"open each page, create a connection from an identity, and resize","expected":"rows keep status and action together with one primary action, the identity is preselected, and nothing overflows","check":"managed Playwright geometry checks and screenshot review","surfaces":["desktop/connection","desktop/new-connection","desktop/new-identity","phone/connection","phone/new-connection","phone/new-identity"]}]}
```

## Verification

The main risk is losing trust or enrollment state when rows move. Keep the
existing focus, stale-stamp, and secret-clearing tests passing. Compare
screenshots with the previews.

```bash
(cd apps/web && pnpm exec vitest run components/settings/ssh-connections components/settings/ssh-identity-file-field.test.tsx)
(cd apps/web && pnpm run typecheck && pnpm run i18n:check && pnpm run i18n:ratchet)
(cd apps/web && pnpm e2e:run --host --project chromium tests/settings/ssh-management-layout.spec.ts tests/settings/ssh-access-setup.spec.ts tests/settings/ssh-diagnostics.spec.ts)
(cd apps/web && pnpm e2e:run --host --project mobile-chrome tests/settings/mobile-ssh-management-layout.spec.ts tests/settings/mobile-ssh-access-setup.spec.ts tests/settings/mobile-ssh-diagnostics.spec.ts)
```

## Files likely touched

- The scenario inputs above and `apps/web/src/locales/*/settings.json`.

## Dependencies

- Task 02 supplies the result shown in the Sign-in row.

## Risks

- `SSHIdentityFileField` also serves Remote Docker. Keep its value contract.

## Parallelism

`sequential`

## Inputs

- Design section Page composition.
- `DESIGN.md` Settings layout and the mobile parity skill.

## Results


Absolute-path selection failed before implementation, then passed. Browser checks caught a two-column form below 768px; the responsive guard fixes it. Updated obsolete diagnostics geometry and failure fixtures to the row layout and persisted-result contract. Final verification: 135 frontend tests, typecheck, changed-file lint, locale checks, 16 desktop and 9 phone browser checks pass. Reviewed settled desktop and phone captures, including pseudo-locale and 767/768px boundaries.

```json
[{"id":"form-logic","attempt":1,"revision":"8999931fd77f580b8f8fae75fd9012e868e2348c+dirty","digest":"722fd533d0ab1cc1e92a248793d1e4a949744ea0da2d705168fc729945209159","observed":"Absolute-path selection failed before implementation, then passed. Browser checks caught a two-column form below 768px; the responsive guard fixes it. Updated obsolete diagnostics geometry and failure fixtures to the row layout and persisted-result contract. Final verification: 135 frontend tests, typecheck, changed-file lint, locale checks, 16 desktop and 9 phone browser checks pass. Reviewed settled desktop and phone captures, including pseudo-locale and 767/768px boundaries.","evidence":[".cache/upgrade/ssh-setup-proof/layout-unit.log",".cache/upgrade/ssh-setup-proof/layout-typecheck.log",".cache/upgrade/ssh-setup-proof/layout-lint.log",".cache/upgrade/ssh-setup-proof/layout-i18n.log",".cache/upgrade/ssh-setup-proof/layout-ratchet.log",".cache/upgrade/ssh-setup-proof/layout-final-desktop/browser.log",".cache/upgrade/ssh-setup-proof/layout-final-phone/browser.log"],"review":{},"verdict":"pass","sha256":{".cache/upgrade/ssh-setup-proof/layout-unit.log":"2d712438bf4f695ff3eda92bae87d70f92f392beef3f47be297b87dd23237248",".cache/upgrade/ssh-setup-proof/layout-lint.log":"5745a06b21b3ac22f212b2d1e82212bb02b3dc6398ef0306e74a495533acf1ea",".cache/upgrade/ssh-setup-proof/layout-ratchet.log":"5b773147dbf1360ca9416b88803a71a8257e9740518f51d6d0673479eca1813c",".cache/upgrade/ssh-setup-proof/layout-i18n.log":"59094be755901240194260db02379b4fe0596c2f8ce4ca43dbd31ebc05992b2b",".cache/upgrade/ssh-setup-proof/layout-final-desktop/browser.log":"a8e3af0c8abe07bf3161b866bccb1c84739c6e4f9afe80dc6c69b3d99d1b760a",".cache/upgrade/ssh-setup-proof/layout-typecheck.log":"21de4e99431b171314f334033bafca68fb74d54894a89bd08b8d0bc7b388f74d",".cache/upgrade/ssh-setup-proof/layout-final-phone/browser.log":"79cc0fb16d2fd8a721e4681025145d14de22e015d72b08a6add2b20644c41e6c"}},{"id":"page-layout","attempt":1,"revision":"8999931fd77f580b8f8fae75fd9012e868e2348c+dirty","digest":"722fd533d0ab1cc1e92a248793d1e4a949744ea0da2d705168fc729945209159","observed":"Absolute-path selection failed before implementation, then passed. Browser checks caught a two-column form below 768px; the responsive guard fixes it. Updated obsolete diagnostics geometry and failure fixtures to the row layout and persisted-result contract. Final verification: 135 frontend tests, typecheck, changed-file lint, locale checks, 16 desktop and 9 phone browser checks pass. Reviewed settled desktop and phone captures, including pseudo-locale and 767/768px boundaries.","evidence":[".cache/upgrade/ssh-setup-proof/layout-unit.log",".cache/upgrade/ssh-setup-proof/layout-typecheck.log",".cache/upgrade/ssh-setup-proof/layout-lint.log",".cache/upgrade/ssh-setup-proof/layout-i18n.log",".cache/upgrade/ssh-setup-proof/layout-ratchet.log",".cache/upgrade/ssh-setup-proof/layout-final-desktop/browser.log",".cache/upgrade/ssh-setup-proof/layout-final-phone/browser.log"],"review":{"desktop/connection":{"capture":".cache/upgrade/ssh-setup-proof/layout-final-desktop/captures/settings-ssh-management-la-9dab5-H-detail-and-edit-at-1280px-chromium/ssh-connection-detail.png","simplicity_verdict":"pass","simplicity":"One Access group keeps sign-in, server trust and local checks together; forms expose only source-relevant inputs and preserve the selected identity.","visual_verdict":"pass","visual":"Desktop uses aligned compact rows and two-column connection fields; phone stacks inputs and full-width row actions. Form captures wait for animations to settle. Geometry and pseudo-locale checks pass."},"desktop/new-connection":{"capture":".cache/upgrade/ssh-setup-proof/layout-final-desktop/captures/settings-ssh-management-la-4d5a6-on-and-submit-backend-paths-chromium/new-connection-1280.png","simplicity_verdict":"pass","simplicity":"One Access group keeps sign-in, server trust and local checks together; forms expose only source-relevant inputs and preserve the selected identity.","visual_verdict":"pass","visual":"Desktop uses aligned compact rows and two-column connection fields; phone stacks inputs and full-width row actions. Form captures wait for animations to settle. Geometry and pseudo-locale checks pass."},"desktop/new-identity":{"capture":".cache/upgrade/ssh-setup-proof/layout-final-desktop/captures/settings-ssh-management-la-4d5a6-on-and-submit-backend-paths-chromium/new-identity-1280.png","simplicity_verdict":"pass","simplicity":"One Access group keeps sign-in, server trust and local checks together; forms expose only source-relevant inputs and preserve the selected identity.","visual_verdict":"pass","visual":"Desktop uses aligned compact rows and two-column connection fields; phone stacks inputs and full-width row actions. Form captures wait for animations to settle. Geometry and pseudo-locale checks pass."},"phone/connection":{"capture":".cache/upgrade/ssh-setup-proof/layout-final-phone/captures/settings-mobile-ssh-manage-1ebf9-t-phone-SSH-detail-and-edit-mobile-chrome/ssh-connection-detail.png","simplicity_verdict":"pass","simplicity":"One Access group keeps sign-in, server trust and local checks together; forms expose only source-relevant inputs and preserve the selected identity.","visual_verdict":"pass","visual":"Desktop uses aligned compact rows and two-column connection fields; phone stacks inputs and full-width row actions. Form captures wait for animations to settle. Geometry and pseudo-locale checks pass."},"phone/new-connection":{"capture":".cache/upgrade/ssh-setup-proof/layout-final-phone/captures/settings-mobile-ssh-manage-6a81b-on-and-submit-backend-paths-mobile-chrome/new-connection-390.png","simplicity_verdict":"pass","simplicity":"One Access group keeps sign-in, server trust and local checks together; forms expose only source-relevant inputs and preserve the selected identity.","visual_verdict":"pass","visual":"Desktop uses aligned compact rows and two-column connection fields; phone stacks inputs and full-width row actions. Form captures wait for animations to settle. Geometry and pseudo-locale checks pass."},"phone/new-identity":{"capture":".cache/upgrade/ssh-setup-proof/layout-final-phone/captures/settings-mobile-ssh-manage-6a81b-on-and-submit-backend-paths-mobile-chrome/new-identity-390.png","simplicity_verdict":"pass","simplicity":"One Access group keeps sign-in, server trust and local checks together; forms expose only source-relevant inputs and preserve the selected identity.","visual_verdict":"pass","visual":"Desktop uses aligned compact rows and two-column connection fields; phone stacks inputs and full-width row actions. Form captures wait for animations to settle. Geometry and pseudo-locale checks pass."}},"verdict":"pass","sha256":{".cache/upgrade/ssh-setup-proof/layout-unit.log":"2d712438bf4f695ff3eda92bae87d70f92f392beef3f47be297b87dd23237248",".cache/upgrade/ssh-setup-proof/layout-final-phone/captures/settings-mobile-ssh-manage-6a81b-on-and-submit-backend-paths-mobile-chrome/new-identity-390.png":"16074fb9e9a64c152b957a0c508303b5714aa041904f1b39f66f7b6f4f8f7e42",".cache/upgrade/ssh-setup-proof/layout-lint.log":"5745a06b21b3ac22f212b2d1e82212bb02b3dc6398ef0306e74a495533acf1ea",".cache/upgrade/ssh-setup-proof/layout-final-desktop/captures/settings-ssh-management-la-4d5a6-on-and-submit-backend-paths-chromium/new-identity-1280.png":"07739b5574fef03d34377b8876e7fc06d6b1080bc3b01ae323c6713aeab6e380",".cache/upgrade/ssh-setup-proof/layout-final-phone/captures/settings-mobile-ssh-manage-1ebf9-t-phone-SSH-detail-and-edit-mobile-chrome/ssh-connection-detail.png":"0199432ae2deccd56650fb23abbf7b9b6323c34d2cdba6dc4dcf8afa857333de",".cache/upgrade/ssh-setup-proof/layout-final-desktop/captures/settings-ssh-management-la-9dab5-H-detail-and-edit-at-1280px-chromium/ssh-connection-detail.png":"3783e2a12e57e5b46540c8869da7b52a53222110a71c5371910e5749e6e304ef",".cache/upgrade/ssh-setup-proof/layout-typecheck.log":"21de4e99431b171314f334033bafca68fb74d54894a89bd08b8d0bc7b388f74d",".cache/upgrade/ssh-setup-proof/layout-final-phone/browser.log":"79cc0fb16d2fd8a721e4681025145d14de22e015d72b08a6add2b20644c41e6c",".cache/upgrade/ssh-setup-proof/layout-ratchet.log":"5b773147dbf1360ca9416b88803a71a8257e9740518f51d6d0673479eca1813c",".cache/upgrade/ssh-setup-proof/layout-i18n.log":"59094be755901240194260db02379b4fe0596c2f8ce4ca43dbd31ebc05992b2b",".cache/upgrade/ssh-setup-proof/layout-final-desktop/browser.log":"a8e3af0c8abe07bf3161b866bccb1c84739c6e4f9afe80dc6c69b3d99d1b760a",".cache/upgrade/ssh-setup-proof/layout-final-phone/captures/settings-mobile-ssh-manage-6a81b-on-and-submit-backend-paths-mobile-chrome/new-connection-390.png":"5b4cf33c6e77fbea160720a366996ed71ca540b42de70ef6e82f89f0ea75772b",".cache/upgrade/ssh-setup-proof/layout-final-desktop/captures/settings-ssh-management-la-4d5a6-on-and-submit-backend-paths-chromium/new-connection-1280.png":"9637469001f9c0d0d8f0a010d042fa012cc3e4a5d61ea653b4cf8998407699e9"}}]
```
