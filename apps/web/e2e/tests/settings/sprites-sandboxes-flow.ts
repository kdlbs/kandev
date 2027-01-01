import type { Locator, Page } from "@playwright/test";
import { expect } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import type { PrAssetCapture } from "../../helpers/pr-asset-capture";
import { dwell } from "../../helpers/causal-waits";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { createSpritesProfile } from "../../helpers/profile-layout";

const DATA_LOSS_WARNING = "Files without a pushed commit are lost";

type ListedSprite = {
  name: string;
  health_status: string;
  created_at: string;
  uptime_seconds: number;
  in_use: boolean;
};

function rowFor(page: Page, name: string) {
  return page.locator(`[data-testid="sprites-instance-row"][data-sprite-name="${name}"]`);
}

async function activate(locator: Locator, phone: boolean) {
  if (phone) await locator.tap();
  else await locator.click();
}

async function captureSpriteState(
  capture: PrAssetCapture | undefined,
  shouldCapture: boolean,
  name: string,
  caption: string,
) {
  if (!capture?.capturing || !shouldCapture) return;
  await capture.screenshot(name, { caption });
}

export async function runSpritesSandboxJourney(
  page: Page,
  api: ApiClient,
  phone: boolean,
  prCapture?: PrAssetCapture,
) {
  const suffix = phone ? "phone" : "desktop";
  const fixture = await createSpritesProfile(api, `E2E Sprite sandbox flow ${suffix}`);
  let instances: ListedSprite[] = [
    {
      name: "kandev-e2e-used",
      health_status: "running",
      created_at: "2027-01-01T10:00:00Z",
      uptime_seconds: 3660,
      in_use: true,
    },
    {
      name: "kandev-e2e-free",
      health_status: "cold",
      created_at: "2027-01-01T10:00:00Z",
      uptime_seconds: 90,
      in_use: false,
    },
    {
      name: "kandev-e2e-retry",
      health_status: "starting",
      created_at: "2027-01-01T10:00:00Z",
      uptime_seconds: 15,
      in_use: false,
    },
  ];
  const requests: string[][] = [];
  let failRetryNameOnce = true;
  let failList = true;

  try {
    await page.route("**/api/v1/sprites/status?*", (route) =>
      route.fulfill({
        json: { connected: true, token_configured: true, instance_count: instances.length },
      }),
    );
    await page.route("**/api/v1/sprites/instances?*", (route) =>
      failList
        ? route.fulfill({ status: 502, json: { error: "provider unavailable" } })
        : route.fulfill({ json: instances }),
    );
    await page.route("**/api/v1/sprites/instances/destroy", async (route) => {
      const payload = route.request().postDataJSON() as { names: string[] };
      requests.push(payload.names);
      const results = payload.names.map((name) => {
        if (name === "kandev-e2e-retry" && failRetryNameOnce) {
          failRetryNameOnce = false;
          return { name, destroyed: false, reason: "provider returned HTTP 500" };
        }
        instances = instances.filter((instance) => instance.name !== name);
        return { name, destroyed: true };
      });
      await route.fulfill({ json: { results } });
    });
    await page.route("**/api/v1/sprites/test?*", (route) =>
      route.fulfill({
        json: {
          success: false,
          total_duration_ms: 43,
          sprite_name: "kandev-e2e-probe",
          error: "provider returned HTTP 403",
          steps: [
            { id: "token", state: "success", name: "Get API token", duration_ms: 1, success: true },
            { id: "list", state: "success", name: "List sandboxes", duration_ms: 2, success: true },
            {
              id: "create",
              state: "success",
              name: "Create a temporary sandbox",
              duration_ms: 3,
              success: true,
            },
            {
              id: "command",
              state: "failure",
              name: "Run a command",
              duration_ms: 4,
              success: false,
              error: "provider returned HTTP 403",
            },
            {
              id: "delete",
              state: "success",
              name: "Delete the temporary sandbox",
              duration_ms: 5,
              success: true,
            },
          ],
        },
      }),
    );

    await page.goto(`/settings/executors/${encodeURIComponent(fixture.profileId)}?tab=general`);
    const card = page.getByTestId("sprites-instances-card");
    await expect(card).toBeVisible();
    await expect(card).toContainText("Stopping an agent keeps its sandbox");
    await expect(card.getByTestId("sprites-list-error")).toBeVisible();
    const retryList = card.getByTestId("sprites-list-retry");
    expect((await retryList.boundingBox())?.height).toBeGreaterThanOrEqual(phone ? 44 : 28);
    failList = false;
    await activate(retryList, phone);

    const usedRow = rowFor(page, "kandev-e2e-used");
    await expect(usedRow).toContainText("In use");
    await captureSpriteState(
      prCapture,
      !phone,
      "sandbox-list",
      "Desktop Sprites sandbox list with an in-use marker and destroy actions.",
    );
    const destroyUsed = usedRow.getByRole("button", { name: "Destroy kandev-e2e-used" });
    const actionBounds = await destroyUsed.boundingBox();
    expect(actionBounds?.height).toBeGreaterThanOrEqual(phone ? 44 : 28);
    expect(actionBounds?.width).toBeGreaterThanOrEqual(phone ? 44 : 28);

    await activate(destroyUsed, phone);
    const singleConfirmation = page.getByTestId(
      phone ? "sprites-destroy-mobile-confirmation" : "sprites-destroy-confirmation-popover",
    );
    await expect(singleConfirmation).toBeVisible();
    await expect(singleConfirmation).toContainText("1 of 1 selected sandbox is in use");
    await expect(singleConfirmation).toContainText(DATA_LOSS_WARNING);
    await captureSpriteState(
      prCapture,
      phone,
      "in-use-confirmation",
      "Phone confirmation drawer showing the selected sandbox is in use.",
    );
    if (phone) {
      await expect(singleConfirmation.getByRole("button").nth(0)).toHaveText("Cancel");
      await expect(singleConfirmation.getByRole("button").nth(1)).toHaveText("Destroy sandbox");
    }
    await activate(singleConfirmation.getByRole("button", { name: "Cancel", exact: true }), phone);
    await dwell(
      page,
      150,
      "negative-assertion",
      "cancelled sandbox destruction must send no request",
    );
    expect(requests).toEqual([]);

    await activate(usedRow.getByRole("button", { name: "Destroy kandev-e2e-used" }), phone);
    const confirmSingle = page.getByTestId("sprites-destroy-confirm");
    const confirmBounds = await confirmSingle.boundingBox();
    expect(confirmBounds?.height).toBeGreaterThanOrEqual(phone ? 44 : 24);
    await activate(confirmSingle, phone);
    await expect(usedRow).toHaveCount(0);
    expect(requests[0]).toEqual(["kandev-e2e-used"]);

    await activate(page.getByTestId("sprites-destroy-all"), phone);
    const allConfirmation = page.getByTestId(
      phone ? "sprites-destroy-mobile-confirmation" : "sprites-destroy-all-confirmation",
    );
    await expect(allConfirmation).toContainText("0 of 2 selected sandboxes are in use");
    await expect(allConfirmation).toContainText(DATA_LOSS_WARNING);
    await activate(page.getByTestId("sprites-destroy-confirm"), phone);
    await expect(rowFor(page, "kandev-e2e-free")).toHaveCount(0);
    await expect(rowFor(page, "kandev-e2e-retry").getByRole("status")).toContainText(
      "provider returned HTTP 500",
    );
    expect(requests[1]).toEqual(["kandev-e2e-free", "kandev-e2e-retry"]);

    const retryRow = rowFor(page, "kandev-e2e-retry");
    await activate(retryRow.getByRole("button", { name: "Destroy kandev-e2e-retry" }), phone);
    await activate(page.getByTestId("sprites-destroy-confirm"), phone);
    await expect(retryRow).toHaveCount(0);
    expect(requests[2]).toEqual(["kandev-e2e-retry"]);

    await activate(page.getByTestId("sprites-test-connection"), phone);
    const result = page.getByTestId("sprites-test-result");
    await expect(result).toContainText("Get API token");
    await expect(result).toContainText("List sandboxes");
    await expect(result).toContainText("Create a temporary sandbox");
    await expect(result).toContainText("Run a command");
    await expect(result).toContainText("Delete the temporary sandbox");
    await expect(result).toContainText("provider returned HTTP 403");
    expect(requests).toHaveLength(3);

    if (phone) {
      await assertNoDocumentHorizontalOverflow(page, "phone Sprites sandbox settings");
    }
  } finally {
    await fixture.cleanup();
  }
}
