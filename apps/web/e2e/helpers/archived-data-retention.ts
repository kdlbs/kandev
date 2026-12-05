import { expect, type Page } from "@playwright/test";

const retentionApi = "/api/v1/system/database/archived-data-retention";
export const retentionSettings = "/settings/system/data-storage?tab=database";

export async function analyzeArchivedRetention(page: Page) {
  const card = page.getByTestId("archived-data-retention-card");
  await expect(card).toBeVisible();
  const accepted = page.waitForResponse(
    (response) =>
      new URL(response.url()).pathname === `${retentionApi}/analyze` &&
      response.request().method() === "POST" &&
      response.status() === 202,
  );
  await card.getByTestId("archived-data-analyze").click();
  const response = await accepted;
  const operation = (await response.json()) as { operation_id: string };
  await expect
    .poll(
      async () => {
        const response = await page.request.get(retentionApi);
        const status = (await response.json()) as {
          last_analysis?: { id: string; state: string };
        };
        if (status.last_analysis?.id !== operation.operation_id) return "pending";
        return status.last_analysis.state;
      },
      { timeout: 30_000 },
    )
    .toMatch(/succeeded|partial/);
  await expect(card.getByTestId("archived-data-estimate")).not.toContainText("Not analyzed");
}
