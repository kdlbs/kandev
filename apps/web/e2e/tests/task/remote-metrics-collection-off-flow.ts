import { expect, type Page } from "@playwright/test";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import type { PrAssetCapture } from "../../helpers/pr-asset-capture";
import {
  createMetricsTask,
  installControlledMetricsSocket,
  installRemoteEnvironmentResponse,
  installRemoteSessionStateResponse,
  makeRemoteMetrics,
  selectMetricsSession,
} from "./remote-03-metrics-helpers";

const EXECUTION_ID = "metrics-execution-collection-off";

type Context = {
  page: Page;
  api: ApiClient;
  seedData: SeedData;
  capture: PrAssetCapture;
};

/** Status bar metrics stay off throughout, which must not hide the environment's readings. */
export async function openCollectionSettingFromTaskCloud(
  { page, api, seedData, capture }: Context,
  phone: boolean,
): Promise<void> {
  const before = (await api.getUserSettings()).settings;
  await api.rawRequest("PATCH", "/api/v1/user/settings", {
    system_metrics_display: { show_in_topbar: false, simplified: false },
    prevent_auto_start_agent_on_open: true,
  });
  try {
    const remote = await createMetricsTask(api, seedData, "Remote metrics collection off");
    const environment = { ...remote, executionId: EXECUTION_ID, remoteMetrics: null };
    const socket = await installControlledMetricsSocket(page);
    await installRemoteEnvironmentResponse(page, environment);
    await installRemoteSessionStateResponse(page, environment, EXECUTION_ID);
    socket.setRemoteRuntime(remote.sessionId, EXECUTION_ID);
    await page.goto(`/t/${remote.taskId}`);
    await socket.waitForConnection();
    await selectMetricsSession(page, remote, "sprites", EXECUTION_ID);

    await page.getByTestId("executor-settings-button").click();
    const section = page.getByTestId("remote-resource-metrics");
    await expect(section).toBeVisible();
    await expect.poll(() => socket.countAction("system.metrics.subscribe")).toBe(1);

    await socket.publish("on", makeRemoteMetrics(remote, EXECUTION_ID, { cpu: 7 }));
    await expect(section.getByLabel("CPU 7%")).toBeVisible();

    await socket.publish(
      "off",
      makeRemoteMetrics(remote, EXECUTION_ID, { collectExecution: false }),
    );
    await expect(section).toContainText("Resource collection is off.");
    await expect(section.getByTestId("remote-resource-usage")).toHaveCount(0);
    const link = section.getByRole("link", { name: "Turn on" });
    await link.scrollIntoViewIfNeeded();
    if (phone) expect((await link.boundingBox())!.height).toBeGreaterThanOrEqual(44);
    await assertNoDocumentHorizontalOverflow(page);
    await capture.screenshot(`resource-collection-off-${phone ? "phone" : "desktop"}`, {
      caption: "The task cloud links to the setting when resource collection is off",
    });

    await link.click();
    await expect(page).toHaveURL(/\/settings\/preferences\/appearance#setting-resource-metrics$/);
    const target = page.locator('[data-settings-target="setting-resource-metrics"]');
    await expect(target).toHaveAttribute("data-settings-target-highlight", "true");
    const collectionSwitch = target.locator("#collect-execution-metrics");
    await expect(collectionSwitch).toBeEnabled();
    await expect(collectionSwitch).toBeInViewport({ ratio: 1 });
    await capture.screenshot(`resource-collection-on-setting-${phone ? "phone" : "desktop"}`, {
      caption: "The collection setting switch is visible after opening it from the task cloud",
    });
  } finally {
    await api.rawRequest("PATCH", "/api/v1/user/settings", {
      system_metrics_display: before.system_metrics_display,
      prevent_auto_start_agent_on_open: before.prevent_auto_start_agent_on_open === true,
    });
  }
}
