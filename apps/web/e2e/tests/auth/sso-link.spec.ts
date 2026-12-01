import { devices, test } from "@playwright/test";
import {
  proveConcurrentBootDelivery,
  proveIdentityManagement,
  proveLinkSessionLoss,
  provePairedIdentityReadback,
  proveRevokedDeliveryDoesNotReplaceSuccessor,
} from "./sso-bound-browser-helpers";

test("SSO-04 paired identity readback", async ({ browser }) => {
  await provePairedIdentityReadback(browser, devices["Desktop Chrome"]);
});

test("manage sign-in methods on desktop", async ({ browser }) => {
  await proveIdentityManagement(browser, devices["Desktop Chrome"]);
});

test("does not link a session revoked during the desktop redirect", async ({ browser }) => {
  await proveLinkSessionLoss(browser, devices["Desktop Chrome"]);
});

test("a late desktop credential response cannot replace the reissued session", async ({
  browser,
}) => {
  await proveRevokedDeliveryDoesNotReplaceSuccessor(browser, devices["Desktop Chrome"]);
});

for (const outcome of ["deliver", "navigate", "close", "abort"] as const) {
  for (const renewal of [false, true]) {
    test(`desktop: ${outcome} a held ${renewal ? "renewal" : "initial binding"} response`, async ({
      browser,
    }) => {
      await proveConcurrentBootDelivery(browser, devices["Desktop Chrome"], outcome, renewal);
    });
  }
}
