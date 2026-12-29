import { expect, test, type Locator, type Page } from "@playwright/test";
import type { ApiClient } from "./api-client";

const endpoint = "/api/v1/user/settings";
const capture = (page: Page, name: string) =>
  page.screenshot({ path: test.info().outputPath(name + ".png") });

async function selectWidth(page: Page, label: string, mobile: boolean) {
  const trigger = page.getByRole("combobox", { name: "Markdown preview width", exact: true });
  await trigger.scrollIntoViewIfNeeded();
  if (mobile) {
    expect((await trigger.boundingBox())!.height).toBeGreaterThanOrEqual(44);
    await trigger.tap();
  } else await trigger.press("Enter");
  const option = page.getByRole("listbox").getByRole("option", { name: label, exact: true });
  if (mobile) await option.tap();
  else await option.press("Enter");
  await expect(trigger).toHaveText(label);
}

async function checkRecovery(page: Page, body: Locator, mobile: boolean) {
  const bar = page.getByTestId("settings-floating-save");
  await selectWidth(page, "Wide", mobile);
  await expect(bar).toBeVisible();
  await capture(page, "draft");
  await bar.getByRole("button", { name: "Reset", exact: true }).click();
  await expect(page.getByRole("combobox", { name: "Markdown preview width" })).toHaveText(
    "Compact",
  );
  await selectWidth(page, "Wide", mobile);
  await page.route(
    "**" + endpoint,
    (route) => route.fulfill({ status: 500, json: { error: "Save failed" } }),
    { times: 1 },
  );
  await bar.getByRole("button", { name: "Save changes", exact: true }).click();
  const retry = bar.getByRole("button", { name: "Retry save" });
  await expect(retry).toBeVisible();
  await expect(page.getByRole("combobox", { name: "Markdown preview width" })).toHaveText("Wide");
  await expect(body).toHaveCSS("max-width", "768px");
  await capture(page, "failure");
  await retry.click();
  await expect(bar).toBeHidden();
  await capture(page, "retry");
}

const caps = { Compact: 768, Wide: 1024, Full: Infinity };
async function measure(body: Locator, width: keyof typeof caps) {
  const cap = caps[width];
  await expect(body).toHaveCSS("max-width", Number.isFinite(cap) ? cap + "px" : "none");
  const { available, actual } = await body.evaluate((el) => {
    const parent = el.parentElement!;
    const css = getComputedStyle(parent);
    return {
      available: parent.clientWidth - parseFloat(css.paddingLeft) - parseFloat(css.paddingRight),
      actual: el.getBoundingClientRect().width,
    };
  });
  expect(Math.abs(actual - Math.min(available, cap))).toBeLessThan(1);
  await test.info().attach("Markdown preview width", {
    body: JSON.stringify({ width, available, actual }),
    contentType: "application/json",
  });
  return actual;
}

// @covers AC-UI-MARKDOWN-PREVIEW-WIDTH-001.1 AC-UI-MARKDOWN-PREVIEW-WIDTH-001.2 AC-UI-MARKDOWN-PREVIEW-WIDTH-001.3 AC-UI-MARKDOWN-PREVIEW-WIDTH-001.4
export async function checkPreviewWidth(
  preview: Locator,
  api: ApiClient,
  kind: "file" | "review",
  mobile: boolean,
  reopen: () => Promise<void>,
) {
  const page = preview.page();
  const body = preview.locator(".markdown-body");
  const viewport = page.viewportSize();
  const settings = await page.context().newPage();
  const read = async () =>
    (await (await api.rawRequest("GET", endpoint)).json()).settings.markdown_preview_width;
  const original = await read();
  try {
    if (!mobile) await page.setViewportSize({ width: 2400, height: 1000 });
    if (kind === "file") {
      await settings.goto(mobile ? "/settings" : "/settings/preferences/appearance");
      const scope = settings.getByTestId(mobile ? "settings-index" : "app-sidebar-settings-mode");
      await scope
        .getByRole("searchbox", { name: "Search settings" })
        .fill("Markdown preview width");
      await scope
        .getByRole("link")
        .filter({ hasText: /^Markdown preview width/ })
        .click();
      await expect(settings).toHaveURL(/#setting-markdown-preview-width$/);
      await expect(
        settings.getByRole("combobox", { name: "Markdown preview width" }),
      ).toBeFocused();
    } else await settings.goto("/settings/preferences/terminal-editors");
    const bar = settings.getByTestId("settings-floating-save");
    for (const width of ["Wide", "Full", "Compact"] as const) {
      if (kind === "file" && width === "Wide") await checkRecovery(settings, body, mobile);
      else {
        await selectWidth(settings, width, mobile);
        await bar.getByRole("button", { name: "Save changes", exact: true }).click();
        await expect(bar).toBeHidden();
      }
      expect(await read()).toBe(width.toLowerCase());
      await measure(body, width);
      await capture(page, kind + "-" + width.toLowerCase());
      if (width === "Full") {
        await settings.reload();
        await expect(settings.getByRole("combobox", { name: "Markdown preview width" })).toHaveText(
          width,
        );
        await page.reload();
        await reopen();
        const fullWidth = await measure(body, width);
        await capture(page, kind + "-reloaded");
        if (!mobile) {
          await page.setViewportSize({ width: 1280, height: 900 });
          await expect
            .poll(() => body.evaluate((el) => el.getBoundingClientRect().width))
            .toBeLessThan(fullWidth);
          await measure(body, width);
          await page.setViewportSize({ width: 2400, height: 1000 });
          await expect
            .poll(() => body.evaluate((el) => el.getBoundingClientRect().width))
            .toBe(fullWidth);
        }
      }
    }
  } finally {
    if (!mobile && viewport) await page.setViewportSize(viewport);
    await settings.close();
    await api.rawRequest("PATCH", endpoint, { markdown_preview_width: original });
  }
}
