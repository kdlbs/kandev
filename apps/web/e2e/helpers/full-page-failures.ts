import type { Page } from "@playwright/test";
import { expect } from "../fixtures/test-base";

/** Rejects the startup chain after the entry chunk loads and before React mounts. */
export async function openFailedStartup(page: Page) {
  await page.addInitScript(() => {
    let payload: { runtime?: Record<string, unknown> } | undefined;
    Object.defineProperty(window, "__KANDEV_BOOT_PAYLOAD__", {
      configurable: true,
      get: () => payload,
      set: (value: { runtime?: Record<string, unknown> }) => {
        payload = { ...value, runtime: { ...value.runtime, titlePrefix: "Startup failure" } };
      },
    });
    Object.defineProperty(document, "title", {
      configurable: true,
      get: () => "Kandev",
      set: () => {
        throw new Error("Startup failure requested by the test");
      },
    });
  });
  await page.goto("/");
  const recovery = page.getByRole("alert").filter({ hasText: "Kandev could not start" });
  await expect(recovery).toBeVisible();
  await expect(recovery.getByRole("button", { name: "Reload" })).toBeVisible();
  return recovery;
}

export async function openFailedRoute(page: Page) {
  await page.route("**/assets/settings-routes-*.js", (route) => route.abort("failed"));
  await page.goto("/settings/system/updates?token=secret-value");
  const recovery = page.getByRole("alert").filter({ hasText: "This page crashed" });
  await expect(recovery).toBeVisible();
  await expect(recovery).toContainText("The rest of Kandev still works.");
  return recovery;
}

export async function expectErrorDetailsCopied(page: Page): Promise<void> {
  await page.evaluate(() => {
    Object.defineProperty(navigator, "clipboard", {
      configurable: true,
      value: {
        writeText: async (text: string) => Reflect.set(window, "__KANDEV_E2E_COPIED__", text),
      },
    });
  });
  await page.getByRole("button", { name: "Copy error details" }).click();
  await expect(page.getByText("Error details copied.")).toBeVisible();
  const details = await page.evaluate(() => Reflect.get(window, "__KANDEV_E2E_COPIED__") as string);
  expect(details).toContain("/settings/system/updates");
  expect(details).toContain("settings-routes-");
  expect(details).not.toContain("secret-value");
}

/** Drives the offline page's own timer, so no real interval has to elapse. */
export async function expectOfflinePageRecovers(
  page: Page,
  capture: () => Promise<void>,
): Promise<void> {
  let ready = false;
  let probes = 0;
  await page.route("**/ready", async (route) => {
    probes += 1;
    await (ready ? route.fulfill({ status: 200, body: "ok" }) : route.abort("failed"));
  });
  await page.addInitScript(() => {
    Object.defineProperty(document, "hidden", {
      configurable: true,
      get: () => Reflect.get(window, "__KANDEV_E2E_HIDDEN__") === true,
    });
  });
  await page.clock.install();
  await page.goto("/offline.html?keep=1");
  await expect(page.getByRole("heading", { name: "Cannot reach Kandev" })).toBeVisible();
  await expect(page.getByText("Check that Kandev is running")).toBeVisible();
  await capture();

  await page.evaluate(() => Reflect.set(window, "__KANDEV_E2E_HIDDEN__", true));
  await page.clock.runFor(10_000);
  expect(probes).toBe(0);

  await page.evaluate(() => Reflect.set(window, "__KANDEV_E2E_HIDDEN__", false));
  const failedProbe = page.waitForEvent("requestfailed", (request) =>
    request.url().endsWith("/ready"),
  );
  await page.clock.runFor(5_000);
  await failedProbe;
  expect(probes).toBe(1);

  ready = true;
  const reloaded = page.waitForEvent("domcontentloaded");
  await page.clock.runFor(5_000);
  await reloaded;
  expect(new URL(page.url()).search).toBe("?keep=1");

  const retried = page.waitForEvent("domcontentloaded");
  await page.getByRole("button", { name: "Try now" }).click();
  await retried;
}
