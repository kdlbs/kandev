import type { Page } from "@playwright/test";
import { expect } from "../fixtures/test-base";
import type { BackendContext } from "../fixtures/backend";
import { waitForHttp } from "./causal-waits";

const DOCUMENT_MARKER = "__KANDEV_E2E_DOCUMENT__";

/** Tags the live document so a test can tell whether it was replaced. */
export async function markDocument(page: Page): Promise<void> {
  await page.evaluate((key) => Reflect.set(window, key, true), DOCUMENT_MARKER);
}

export async function isMarkedDocument(page: Page): Promise<boolean> {
  return page.evaluate((key) => Reflect.get(window, key) === true, DOCUMENT_MARKER);
}

/** Counts main-frame document requests from the moment it is called. */
export function countDocumentRequests(page: Page): () => number {
  let requests = 0;
  page.on("request", (request) => {
    if (request.isNavigationRequest() && request.frame() === page.mainFrame()) requests += 1;
  });
  return () => requests;
}

export async function openSettledPage(page: Page, path: string): Promise<void> {
  await page.goto(path);
  await expect(page.getByTestId("app-shell")).toBeVisible();
  await page.waitForLoadState("networkidle");
}

export async function restartUnderPage(page: Page, backend: BackendContext): Promise<void> {
  const identityConfirmed = waitForHttp(page, "GET", /^\/api\/v1\/system\/info$/, {
    predicate: (response) => response.ok(),
  });
  await backend.restart();
  await identityConfirmed;
}

export async function expectUntouchedPageReloadsOnce(
  page: Page,
  backend: BackendContext,
): Promise<void> {
  const path = "/tasks?e2e=keep";
  await openSettledPage(page, path);
  const url = page.url();
  const bootId = () =>
    page.evaluate(
      () =>
        (window as unknown as { __KANDEV_BOOT_PAYLOAD__?: { runtime?: { bootId?: string } } })
          .__KANDEV_BOOT_PAYLOAD__?.runtime?.bootId,
    );
  const previousBootId = await bootId();
  const documentRequests = countDocumentRequests(page);
  const reloaded = page.waitForEvent("domcontentloaded", { timeout: 60_000 });

  await backend.restart();
  await reloaded;

  await expect(page.getByTestId("app-shell")).toBeVisible();
  await page.waitForLoadState("networkidle");
  expect(page.url()).toBe(url);
  expect(await bootId()).not.toBe(previousBootId);
  expect(documentRequests()).toBe(1);
  await expect(page.getByTestId("backend-reload-required-alert")).toHaveCount(0);
}
