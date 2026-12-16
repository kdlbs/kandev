import { expect, type Page } from "@playwright/test";
import { waitForFiniteAnimations } from "../../helpers/animations";
import type { PrAssetCapture } from "../../helpers/pr-asset-capture";
import {
  assertSavedLifetime,
  captureTokenSurface,
  formattedLocalExpiry,
  type SavedTokenRecord,
} from "./token-expiration-helpers";

export async function repeatTokenCreation(page: Page, touch: boolean, capture?: PrAssetCapture) {
  const prefix = touch ? "phone" : "desktop";
  const activate = async (testId: string) => {
    const target = page.getByTestId(testId);
    if (touch) await target.tap();
    else await target.click();
  };
  const chooseOption = async (testId: string, name: string) => {
    const trigger = page.getByTestId(testId);
    if (touch) await trigger.tap();
    else await trigger.click();
    const listbox = page.getByRole("listbox");
    await expect(listbox).toBeVisible();
    await waitForFiniteAnimations(listbox);
    const options = listbox.getByRole("option");
    await expect(options).toHaveCount(5);
    const heights = await options.evaluateAll((elements) =>
      elements.map((element) => element.getBoundingClientRect().height),
    );
    for (const height of heights) {
      if (touch) expect(height).toBeGreaterThanOrEqual(44);
      else {
        expect(height).toBeGreaterThanOrEqual(24);
        expect(height).toBeLessThanOrEqual(32);
      }
    }
    const option = listbox.getByRole("option", { name, exact: true });
    if (touch) await option.tap();
    else await option.click();
    await expect(listbox).toBeHidden();
  };
  await page.goto("/settings/account/tokens");
  await expect(page.getByTestId("api-tokens-card")).toBeVisible();
  await activate("api-tokens-create");
  if (touch) {
    await expect(page.locator('[data-slot="drawer-content"]')).toBeVisible();
  }
  const name = page.getByTestId("api-tokens-name");
  const expiration = page.getByTestId("api-tokens-expiration");
  const summary = page.getByTestId("api-tokens-expiration-summary");
  await expect(expiration).toContainText("No expiration");
  await expect(summary).toHaveText("Valid until revoked.");
  await name.fill("first fixture token");
  await captureTokenSurface(page, capture, `${prefix}-personal`, "Personal token default lifetime");

  await chooseOption("api-tokens-expiration", "Custom days");
  await expect(expiration).toContainText("Custom days");
  const days = page.getByTestId("api-tokens-expiration-days");
  const inlineError = page.getByTestId("api-tokens-expiration-error");
  const submit = page.getByTestId("api-tokens-mint-submit");
  await days.fill("0");
  await expect(inlineError).toBeVisible();
  await expect(inlineError).toHaveAttribute("role", "alert");
  await expect(days).toHaveAttribute("aria-invalid", "true");
  await expect(submit).toBeDisabled();
  await captureTokenSurface(page, capture, `${prefix}-invalid`, "Invalid custom lifetime");

  if (touch) await days.tap();
  else await days.focus();
  await page.keyboard.press("Control+A");
  await page.keyboard.type("14");
  await expect(inlineError).toHaveCount(0);
  await expect(days).toHaveValue("14");
  await expect(summary).toContainText("Estimated expiry");
  await expect(submit).toBeEnabled();

  let rejectedOnce = false;
  const tokensRoute = "**/api/v1/auth/tokens";
  await page.route(tokensRoute, async (route) => {
    if (route.request().method() === "POST" && !rejectedOnce) {
      rejectedOnce = true;
      await route.fulfill({
        status: 400,
        contentType: "application/json",
        body: JSON.stringify({ error: "unsupported token lifetime" }),
      });
      return;
    }
    await route.continue();
  });
  try {
    await activate("api-tokens-mint-submit");
    const requestError = page.getByTestId("api-tokens-mint-error");
    await expect(requestError).toBeVisible();
    await expect(requestError).toContainText("unsupported token lifetime");
    await expect(name).toHaveValue("first fixture token");
    await expect(expiration).toContainText("Custom days");
    await expect(days).toHaveValue("14");
    await captureTokenSurface(
      page,
      capture,
      `${prefix}-retry`,
      "Rejected lifetime keeps the draft",
    );

    const firstResponse = page.waitForResponse(
      (response) =>
        response.url().includes("/api/v1/auth/tokens") &&
        response.request().method() === "POST" &&
        response.status() === 201,
    );
    await activate("api-tokens-mint-submit");
    const firstBody = (await (await firstResponse).json()) as {
      record: SavedTokenRecord;
    };
    assertSavedLifetime(firstBody.record, 336);
    const firstExpiry = firstBody.record.expires_at as string;
    const firstFormattedExpiry = await formattedLocalExpiry(page, firstExpiry);
    const resultExpiry = page.getByTestId("api-tokens-result-expiration");
    await expect(resultExpiry).toContainText("Expires");
    await expect(resultExpiry).toContainText(firstFormattedExpiry);
    const firstField = page.getByTestId("api-tokens-raw-value");
    await expect(firstField).toBeVisible();
    const first = await firstField.inputValue();
    expect(first.length > 0).toBe(true);
    await captureTokenSurface(page, capture, `${prefix}-result`, "One-time result expiration");

    const done = page.getByRole("button", { name: "Done" });
    if (touch) await done.tap();
    else await done.click();
    await expect(page.getByRole("dialog")).toBeHidden();

    const firstRow = page.getByTestId("api-tokens-row").filter({ hasText: "first fixture token" });
    await expect(firstRow).toHaveCount(1);
    await expect(firstRow.getByTestId("api-tokens-row-expiration")).toContainText(
      firstFormattedExpiry,
    );
    await captureTokenSurface(page, capture, `${prefix}-list`, "Expiring token in the list");

    await page.reload();
    await expect(page.getByTestId("api-tokens-card")).toBeVisible();
    await expect(firstRow).toHaveCount(1);
    await expect(firstRow.getByTestId("api-tokens-row-expiration")).toContainText(
      firstFormattedExpiry,
    );

    await activate("api-tokens-create");
    await expect(name).toHaveValue("");
    await expect(expiration).toContainText("No expiration");
    await expect(summary).toHaveText("Valid until revoked.");
    await expect(page.getByTestId("api-tokens-expiration-days")).toHaveCount(0);
    await expect(page.getByTestId("api-tokens-raw-value")).toHaveCount(0);

    await name.fill("second fixture token");
    const secondResponse = page.waitForResponse(
      (response) =>
        response.url().includes("/api/v1/auth/tokens") &&
        response.request().method() === "POST" &&
        response.status() === 201,
    );
    await activate("api-tokens-mint-submit");
    const secondBody = (await (await secondResponse).json()) as {
      record: SavedTokenRecord;
    };
    assertSavedLifetime(secondBody.record, null);
    await expect(page.getByTestId("api-tokens-result-expiration")).toHaveText("No expiration");
    const secondField = page.getByTestId("api-tokens-raw-value");
    await expect(secondField).toBeVisible();
    const second = await secondField.inputValue();
    expect(second.length > 0 && second !== first).toBe(true);
    const finish = page.getByRole("button", { name: "Done" });
    if (touch) await finish.tap();
    else await finish.click();

    await page.reload();
    await expect(page.getByTestId("api-tokens-card")).toBeVisible();
    const secondRow = page
      .getByTestId("api-tokens-row")
      .filter({ hasText: "second fixture token" });
    await expect(secondRow).toHaveCount(1);
    await expect(secondRow.getByTestId("api-tokens-row-expiration")).toHaveText("No expiration");

    await activate("api-tokens-create");
    await name.fill("discard outside");
    const overlay = touch ? '[data-slot="drawer-overlay"]' : '[data-slot="dialog-overlay"]';
    await page.locator(overlay).click({ position: { x: 2, y: 2 } });
    await expect(page.getByRole("dialog")).toBeHidden();
    await activate("api-tokens-create");
    await expect(name).toHaveValue("");
    await expect(expiration).toContainText("No expiration");
    if (touch) {
      expect(
        await page.evaluate(
          () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
        ),
      ).toBe(true);
    }
  } finally {
    await page.unroute(tokensRoute);
  }
}
