import { expect, type Page } from "@playwright/test";
import type { PrAssetCapture } from "../../helpers/pr-asset-capture";

export type SavedTokenRecord = {
  created_at: string;
  expires_at: string | null;
};

export function assertSavedLifetime(record: SavedTokenRecord, expectedHours: number | null) {
  if (expectedHours === null) {
    expect(record.expires_at, "unlimited token must not have an expiry").toBeNull();
    return;
  }
  expect(record.expires_at, "finite token must have a saved expiry").not.toBeNull();
  const expiresAt = Date.parse(record.expires_at as string);
  const createdAt = Date.parse(record.created_at);
  expect(Number.isFinite(expiresAt) && Number.isFinite(createdAt)).toBe(true);
  expect(Math.abs(expiresAt - createdAt - expectedHours * 3_600_000)).toBeLessThan(5_000);
}

export async function formattedLocalExpiry(page: Page, iso: string): Promise<string> {
  return page.evaluate(
    (value) =>
      new Intl.DateTimeFormat("en", { dateStyle: "medium", timeStyle: "short" }).format(
        new Date(value),
      ),
    iso,
  );
}

export async function captureTokenSurface(
  page: Page,
  capture: PrAssetCapture | undefined,
  name: string,
  caption: string,
) {
  if (!capture?.capturing) return;
  const redaction = await page.addStyleTag({
    content:
      '[data-testid="api-tokens-raw-value"] { color: transparent !important; caret-color: transparent !important; -webkit-text-security: disc !important; }',
  });
  try {
    await capture.screenshot(name, { caption });
  } finally {
    await redaction.evaluate((element) => element.remove());
  }
}
