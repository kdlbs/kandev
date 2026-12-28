/**
 * Mobile-Chrome interaction and geometry coverage for the routine catch-up
 * policy control. The create-dialog and detail-view components have no
 * mobile-specific branching, so touch interactions prove the same policy
 * behavior on a phone viewport while the overflow assertion protects layout.
 */
import { type Page } from "@playwright/test";
import { expect, test } from "../../fixtures/office-fixture";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";

const RETIRED_LABEL = /enqueue.?missed.?with.?cap/i;
const SUMMARIZE_MISSED_LABEL = /Summarize missed.*(once|single)/i;

function catchUpPolicyCombobox(page: Page, detailView = false) {
  if (detailView) return page.getByTestId("routine-catch-up-policy");
  return page.getByText("Catch-up policy", { exact: true }).locator("..").getByRole("combobox");
}

function catchUpMaxInput(page: Page) {
  return page.getByText("Catch-up max", { exact: true }).locator("..").getByRole("spinbutton");
}

async function assertMobileCatchUpPolicyToggles(page: Page, detailView = false) {
  const catchUpMax = catchUpMaxInput(page);
  const policy = () => catchUpPolicyCombobox(page, detailView);

  await expect(policy()).toHaveText(SUMMARIZE_MISSED_LABEL);
  await expect(catchUpMax).toHaveValue("25");
  await catchUpMax.fill("42");
  await expect(catchUpMax).toHaveValue("42");

  await policy().tap();
  await page.getByRole("option", { name: "Skip missed", exact: true }).tap();
  await expect(page.getByText("Catch-up max", { exact: true })).toHaveCount(0);

  await policy().tap();
  await page.getByRole("option", { name: SUMMARIZE_MISSED_LABEL, exact: true }).tap();
  await expect(catchUpMaxInput(page)).toHaveValue("42");
  await expect(page.getByText(RETIRED_LABEL)).toHaveCount(0);
}

test.describe("Mobile routine catch-up policy control", () => {
  test("create dialog: catch-up policy control responds to touch input", async ({
    testPage,
    prCapture,
  }) => {
    await testPage.goto("/office/routines");
    await testPage.getByRole("button", { name: "New Routine" }).tap();

    await testPage.getByLabel("Name").fill("E2E Mobile Catch-up Dialog");
    await testPage.getByText("Assignee", { exact: true }).locator("..").getByRole("combobox").tap();
    await testPage.getByRole("option", { name: "CEO", exact: true }).tap();
    await testPage.getByRole("button", { name: "Next" }).tap();
    await testPage.getByRole("button", { name: "Next" }).tap();

    await expect(testPage.getByText("Catch-up policy", { exact: true })).toBeVisible();
    await assertMobileCatchUpPolicyToggles(testPage);
    await assertNoDocumentHorizontalOverflow(testPage);

    await prCapture.screenshot("mobile-create-dialog-catch-up-policy", {
      caption: "Create Routine dialog on a phone viewport with the catch-up policy control",
    });
  });

  test("detail view: catch-up policy control responds to touch input", async ({
    officeApi,
    officeSeed,
    apiClient,
    testPage,
    prCapture,
  }) => {
    const routineName = "E2E Mobile Catch-up Detail Toggle";
    const routine = (await officeApi.createRoutine(officeSeed.workspaceId, {
      name: routineName,
    })) as { id: string };
    expect(routine.id).toBeTruthy();
    await apiClient.seedRoutineTrigger({
      routineId: routine.id,
      kind: "cron",
      cronExpression: "0 9 * * 1-5",
      timezone: "UTC",
      enabled: true,
      nextRunAt: new Date(Date.now() + 24 * 60 * 60 * 1000).toISOString(),
    });

    await testPage.goto(`/office/routines/${routine.id}`);
    await expect(testPage.locator("main input").first()).toHaveValue(routineName, {
      timeout: 10_000,
    });
    expect(testPage.viewportSize()?.width).toBe(393);
    const savedOverview = testPage.getByTestId("routine-saved-overview");
    await expect(savedOverview).toContainText("Saved · Unassigned · Enabled · 0 9 * * 1-5 (UTC)");
    const runBehavior = testPage.getByTestId("routine-run-behavior");
    await expect(runBehavior).toContainText("Run behavior");
    await expect(runBehavior).toContainText("If a run is already active");
    await expect(runBehavior).toContainText("If a run was missed");
    await expect(savedOverview).toContainText("Next run:");

    await assertMobileCatchUpPolicyToggles(testPage, true);
    const catchUpPolicy = catchUpPolicyCombobox(testPage, true);
    await expect(catchUpPolicy).toHaveText("Summarize missed (wakes once)");
    const policyBox = await catchUpPolicy.boundingBox();
    expect(policyBox?.width).toBeGreaterThan(300);
    expect(policyBox?.width).toBeLessThanOrEqual(345);
    await assertNoDocumentHorizontalOverflow(testPage);
    await expect(testPage.getByRole("button", { name: "Run now", exact: true })).toBeVisible();
    const phone = testPage.viewportSize()!;
    await testPage.setViewportSize({ width: 820, height: 1180 });
    await expect(testPage.getByRole("button", { name: "Save", exact: true })).toBeInViewport({
      ratio: 1,
    });
    await testPage.setViewportSize(phone);

    const [saved] = await Promise.all([
      testPage.waitForResponse(
        (response) =>
          response.request().method() === "PATCH" &&
          new URL(response.url()).pathname === `/api/v1/office/routines/${routine.id}`,
      ),
      testPage.getByRole("button", { name: "Save", exact: true }).tap(),
    ]);
    expect(saved.ok()).toBe(true);
    expect((await officeApi.getRoutine(routine.id))["catch_up_policy"]).toBe("summarize_missed");

    await prCapture.screenshot("mobile-detail-view-catch-up-policy", {
      caption:
        "Routine detail view on Pixel 5 with saved schedule, readable run behavior, and the full catch-up policy value",
    });
  });
});
