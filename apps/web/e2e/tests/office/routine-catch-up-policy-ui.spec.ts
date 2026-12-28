import { type Page } from "@playwright/test";
import { test, expect } from "../../fixtures/office-fixture";

/**
 * Routine catch-up policy rename (gap 24): `enqueue_missed_with_cap` ->
 * `summarize_missed`, with the old value accepted forever as a deprecated
 * alias on write and normalized away on read.
 *
 * The catch-up-policy controls below are still proven through pure
 * client-side interaction (matching AC-003.8's own "component test, not a
 * flow" framing) — that needs no server round trip and stays as-is.
 *
 * HISTORICAL NOTE, now closed: `apps/web/lib/state/slices/office/types.ts`'s
 * `Routine` type declared every multi-word field in camelCase while the
 * backend bound and serialized all of them snake_case, so neither the
 * Create Routine dialog's submit nor the detail view's Save round-tripped
 * any of those fields, and a real "seed via API, load the page, expect the
 * persisted policy to render" test was not possible for either surface.
 * `docs/specs/office/requirements/routine-wire-contract.md` fixed the wire
 * boundary; the last test below is that round trip, now that it exists.
 */

const RETIRED_LABEL = /enqueue.?missed.?with.?cap/i;

function catchUpPolicyCombobox(page: Page, detailView = false) {
  if (detailView) return page.getByTestId("routine-catch-up-policy");
  return page.getByText("Catch-up policy", { exact: true }).locator("..").getByRole("combobox");
}

// AC-OFFICE-ROUTINE-CATCHUP-003.6: the summarizing policy's own label
// states a single summarized wake, distinct from catch_up_max's label
// (which states the bound is on ticks counted, not runs created).
const SUMMARIZE_MISSED_LABEL = /Summarize missed.*(once|single)/i;

async function assertCatchUpPolicyToggles(
  page: Page,
  catchUpMaxInput: () => Promise<void> | void,
  detailView = false,
) {
  const policy = () => catchUpPolicyCombobox(page, detailView);
  // Default: summarize_missed, catch-up max visible.
  await expect(policy()).toHaveText(SUMMARIZE_MISSED_LABEL);
  await catchUpMaxInput();

  await policy().click();
  await page.getByRole("option", { name: "Skip missed", exact: true }).click();
  await expect(page.getByText("Catch-up max", { exact: true })).toHaveCount(0);

  await policy().click();
  await page.getByRole("option", { name: SUMMARIZE_MISSED_LABEL, exact: true }).click();
  await catchUpMaxInput();

  await expect(page.getByText(RETIRED_LABEL)).toHaveCount(0);
}

test.describe("Routine catch-up policy UI", () => {
  test.describe.configure({ timeout: 120_000 });

  test("create dialog: catch-up policy control visibility toggles live", async ({
    officeApi,
    officeSeed,
    testPage,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    await testPage.goto("/office/routines");
    await testPage.getByRole("button", { name: "New Routine" }).click();

    await testPage.getByLabel("Name").fill("E2E Catch-up Dialog");
    const agent = await officeApi.getAgent(officeSeed.agentId);
    const agentName = agent.name;
    if (typeof agentName !== "string" || agentName.length === 0) {
      throw new Error(`office seed agent ${officeSeed.agentId} has no name`);
    }
    await testPage
      .getByText("Assignee", { exact: true })
      .locator("..")
      .getByRole("combobox")
      .click();
    const assigneeOption = testPage.getByRole("option", { name: agentName, exact: true });
    await expect(assigneeOption).toBeVisible({ timeout: 60_000 });
    await assigneeOption.click();
    await testPage.getByRole("button", { name: "Next" }).click();
    await testPage.getByRole("button", { name: "Next" }).click();

    await assertCatchUpPolicyToggles(testPage, async () => {
      await expect(testPage.getByLabel("Catch-up max")).toHaveValue("25");
    });
    await prCapture.screenshot("create-dialog-catch-up-policy", {
      caption:
        "Create Routine dialog with the summarize_missed catch-up policy and its catch-up max field",
    });
  });

  test("detail view: catch-up policy control visibility toggles live", async ({
    officeApi,
    officeSeed,
    testPage,
    prCapture,
  }) => {
    const routine = (await officeApi.createRoutine(officeSeed.workspaceId, {
      name: "E2E Catch-up Detail Toggle",
    })) as { id: string };
    expect(routine.id).toBeTruthy();

    await testPage.goto(`/office/routines/${routine.id}`);
    await expect(testPage.getByText("E2E Catch-up Detail Toggle").last()).toBeVisible({
      timeout: 10_000,
    });
    await expect(testPage.getByTestId("routine-saved-overview")).toContainText(
      "Saved · Unassigned · Enabled · No schedule",
    );
    await expect(testPage.getByTestId("routine-run-behavior")).toContainText("Run behavior");
    await expect(testPage.getByText("If a run is already active", { exact: true })).toBeVisible();
    await expect(testPage.getByText("If a run was missed", { exact: true })).toBeVisible();
    await expect(testPage.getByText("When it runs", { exact: true })).toBeVisible();

    await assertCatchUpPolicyToggles(
      testPage,
      async () => {
        await expect(testPage.getByText("Catch-up max", { exact: true })).toBeVisible();
      },
      true,
    );
    await prCapture.screenshot("detail-view-catch-up-policy", {
      caption:
        "Routine detail view with the summarize_missed catch-up policy and its catch-up max field",
    });
  });

  test("API: the deprecated catch-up policy alias is accepted and normalized on read", async ({
    officeApi,
    officeSeed,
    testPage,
  }) => {
    const routine = (await officeApi.createRoutine(officeSeed.workspaceId, {
      name: "E2E Catch-up Legacy Alias",
      catch_up_policy: "enqueue_missed_with_cap",
    })) as { id: string };
    expect(routine.id).toBeTruthy();

    // Real HTTP round trip against the running backend (not just the Go
    // repository-level unit tests): the deprecated alias was accepted on
    // write and is normalized away on read, per AC-003.1/AC-003.2.
    const stored = await officeApi.getRoutine(routine.id);
    expect(stored["catch_up_policy"]).toBe("summarize_missed");

    // The detail page loads cleanly for a routine created with the alias,
    // and the retired string never leaks into rendered copy.
    await testPage.goto(`/office/routines/${routine.id}`);
    await expect(testPage.getByText("E2E Catch-up Legacy Alias")).toBeVisible({ timeout: 10_000 });
    await expect(testPage.getByText(RETIRED_LABEL)).toHaveCount(0);
  });

  test("detail view: seeded non-default catch-up policy renders and Save persists a change", async ({
    officeApi,
    officeSeed,
    testPage,
  }) => {
    // AC-OFFICE-ROUTINE-WIRE-003.1: seeded via the raw snake_case wire key,
    // read back through the fixed adapter rather than the hardcoded
    // `summarize_missed` UI default every routine rendered as before.
    const routine = (await officeApi.createRoutine(officeSeed.workspaceId, {
      name: "E2E Catch-up Wire Round Trip",
      catch_up_policy: "skip_missed",
    })) as { id: string };
    expect(routine.id).toBeTruthy();

    await testPage.goto(`/office/routines/${routine.id}`);
    await expect(testPage.getByText("E2E Catch-up Wire Round Trip")).toBeVisible({
      timeout: 10_000,
    });
    await expect(catchUpPolicyCombobox(testPage, true)).toHaveText("Skip missed");
    await expect(testPage.getByText("Catch-up max", { exact: true })).toHaveCount(0);

    // AC-OFFICE-ROUTINE-WIRE-001.4: Save round-trips the change back to the
    // server under the wire's snake_case key.
    await catchUpPolicyCombobox(testPage, true).click();
    await testPage.getByRole("option", { name: SUMMARIZE_MISSED_LABEL }).click();
    // Observe the save and its new document load before clicking. The current
    // document is already loaded and the form already contains the draft.
    const [saved] = await Promise.all([
      testPage.waitForResponse(
        (response) =>
          response.request().method() === "PATCH" &&
          new URL(response.url()).pathname === `/api/v1/office/routines/${routine.id}`,
      ),
      testPage.waitForEvent("load"),
      testPage
        .getByTestId("office-topbar")
        .getByRole("button", { name: "Save", exact: true })
        .click(),
    ]);
    expect(saved.ok()).toBe(true);
    await expect(testPage.getByText("E2E Catch-up Wire Round Trip")).toBeVisible({
      timeout: 10_000,
    });
    await expect(catchUpPolicyCombobox(testPage, true)).toHaveText(SUMMARIZE_MISSED_LABEL);

    const stored = await officeApi.getRoutine(routine.id);
    expect(stored["catch_up_policy"]).toBe("summarize_missed");
  });
});
