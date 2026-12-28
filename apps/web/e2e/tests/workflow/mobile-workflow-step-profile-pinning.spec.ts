import { expect, test } from "../../fixtures/test-base";
import { dwell } from "../../helpers/causal-waits";
import {
  seedStepProfilePinningFixture,
  waitForTaskStep,
} from "./workflow-step-profile-pinning-helpers";

async function longPress(page: import("@playwright/test").Page, testId: string) {
  const target = page.getByTestId(testId);
  await target.scrollIntoViewIfNeeded();
  const bounds = await target.boundingBox();
  if (!bounds) throw new Error("next-step button has no bounding box");
  const cdp = await page.context().newCDPSession(page);
  const x = bounds.x + bounds.width / 2;
  const y = bounds.y + bounds.height / 2;
  await cdp.send("Input.dispatchTouchEvent", { type: "touchStart", touchPoints: [{ x, y }] });
  await dwell(page, 600, "library-timer", "workflow move long-press threshold settles");
  await cdp.send("Input.dispatchTouchEvent", { type: "touchEnd", touchPoints: [] });
}

test("chooses the agent in the phone move drawer and keeps the selection inside the drawer", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  const fixture = await seedStepProfilePinningFixture(
    testPage,
    apiClient,
    seedData,
    "Phone Pinning",
  );
  await longPress(testPage, "proceed-next-step");
  const form = testPage.getByTestId("workflow-move-options");
  await expect(form).toBeVisible();
  await expect(testPage.getByRole("heading", { name: "Move to Implement" })).toBeVisible();
  const preview = form.getByTestId("workflow-move-preview");
  await expect(preview).toContainText("Continues the current session");
  await expect(preview).not.toContainText(fixture.profileAName);
  const picker = form.getByRole("combobox", { name: "Agent" });
  await picker.tap();
  await testPage.getByRole("option", { name: fixture.profileBName }).tap();
  await expect(form).toBeVisible();
  await expect(form.getByText("Only for this task")).toBeVisible();
  await expect(form.getByRole("button", { name: "Cancel" })).toHaveCount(0);

  const moveRequest = testPage.waitForRequest(
    (request) =>
      request.method() === "POST" &&
      new URL(request.url()).pathname === `/api/v1/tasks/${fixture.taskId}/move`,
  );
  const submit = form.getByTestId("workflow-move-submit");
  const box = await submit.boundingBox();
  expect(box!.height).toBeGreaterThanOrEqual(44);
  await submit.tap();
  expect((await moveRequest).postDataJSON().step_agent_profile_id).toBe(fixture.profileBId);
  await waitForTaskStep(apiClient, fixture.taskId, fixture.implementStepId);
});
