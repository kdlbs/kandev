import { devices, test } from "@playwright/test";
import {
  proveConcurrentBootDelivery,
  proveIdentityManagement,
  proveLinkSessionLoss,
  provePairedIdentityReadback,
  proveRevokedDeliveryDoesNotReplaceSuccessor,
} from "./sso-bound-browser-helpers";

test("SSO-04 paired identity readback", async ({ browser }) => {
  await provePairedIdentityReadback(browser, devices["Pixel 5"]);
});

test("manage sign-in methods on phone", async ({ browser }) => {
  await proveIdentityManagement(browser, devices["Pixel 5"]);
});

test("does not link a session revoked during the phone redirect", async ({ browser }) => {
  await proveLinkSessionLoss(browser, devices["Pixel 5"]);
});

test("a late phone credential response cannot replace the reissued session", async ({
  browser,
}) => {
  await proveRevokedDeliveryDoesNotReplaceSuccessor(browser, devices["Pixel 5"]);
});

for (const outcome of ["deliver", "navigate", "close", "abort"] as const) {
  for (const renewal of [false, true]) {
    test(`phone: ${outcome} a held ${renewal ? "renewal" : "initial binding"} response`, async ({
      browser,
    }) => {
      await proveConcurrentBootDelivery(browser, devices["Pixel 5"], outcome, renewal);
    });
  }
}
