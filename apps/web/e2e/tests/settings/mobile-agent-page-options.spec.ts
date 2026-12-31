import type { AppState } from "@/lib/state/store";
import { test, expect } from "../../fixtures/test-base";
import { openAgentsPageMenu, selectAgentsPageMenuItem } from "../../helpers/agents-settings-menus";

type StoreWindow = Window & {
  __KANDEV_E2E_STORE__?: { getState(): Pick<AppState, "setUpdateAvailableNotification"> };
};

const SWITCH_LABEL = "Hide disabled profiles from navigation";

test.describe("Mobile agent page options", () => {
  test("opens the inset drawer, keeps disabled profiles listed, and saves the preference", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    // Covers AC-AGENTS-PAGE-OPTIONS-001.3 through .8.
    const { agents } = await apiClient.listAgents();
    const agent = agents.find((candidate) =>
      candidate.profiles.some((profile) => profile.id === seedData.agentProfileId),
    );
    if (!agent) throw new Error("The seeded profile owner was not available");
    const profile = await apiClient.createAgentProfile(agent.id, `Mobile options ${Date.now()}`, {
      model: "mock-fast",
    });
    try {
      await apiClient.updateAgentProfile(profile.id, { enabled: false });
      await testPage.goto("/settings/agents");
      const trigger = testPage.getByTestId("agents-page-menu-trigger");
      await expect(trigger).toBeVisible({ timeout: 15_000 });
      await expect
        .poll(
          async () => {
            const box = await trigger.boundingBox();
            return box ? box.height : null;
          },
          { timeout: 10_000 },
        )
        .toBeGreaterThanOrEqual(44);
      const optionsBox = await trigger.boundingBox();
      expect(optionsBox).not.toBeNull();
      expect(optionsBox!.width).toBeGreaterThanOrEqual(44);
      expect(optionsBox!.height).toBeGreaterThanOrEqual(44);

      const menu = await openAgentsPageMenu(testPage, { touch: true });
      const options = menu.getByTestId("agent-options-trigger");
      await expect
        .poll(async () => {
          const box = await options.boundingBox();
          return box ? box.height : null;
        })
        .toBeGreaterThanOrEqual(44);
      await options.tap();
      const drawer = testPage.getByTestId("agent-options-drawer");
      const surface = testPage.getByTestId("agent-options-mobile-card");
      await expect(drawer).toBeVisible();
      await expect(drawer.getByRole("heading", { name: "Agent options" })).toBeVisible();
      await expect(drawer).toHaveAccessibleDescription("Changes apply immediately.");
      const viewport = await testPage.evaluate(() => ({
        width: window.innerWidth,
        height: window.innerHeight,
      }));
      await expect
        .poll(
          async () => {
            const box = await drawer.boundingBox();
            return box ? box.y + box.height <= viewport.height : false;
          },
          { timeout: 10_000 },
        )
        .toBe(true);
      const [drawerBox, surfaceBox] = await Promise.all([
        drawer.boundingBox(),
        surface.boundingBox(),
      ]);
      expect(drawerBox).not.toBeNull();
      expect(surfaceBox).not.toBeNull();
      expect(drawerBox!.x).toBeGreaterThanOrEqual(0);
      expect(drawerBox!.y).toBeGreaterThanOrEqual(0);
      expect(drawerBox!.x + drawerBox!.width).toBeLessThanOrEqual(viewport.width);
      expect(drawerBox!.y + drawerBox!.height).toBeLessThanOrEqual(viewport.height);
      expect(drawerBox!.height).toBeLessThan(viewport.height * 0.7);
      expect(surfaceBox!.x).toBeGreaterThanOrEqual(drawerBox!.x);
      expect(surfaceBox!.x + surfaceBox!.width).toBeLessThanOrEqual(
        drawerBox!.x + drawerBox!.width,
      );

      await testPage.clock.install();
      await testPage.clock.pauseAt(await testPage.evaluate(() => Date.now() + 250));
      await testPage.evaluate(() => {
        const store = (window as StoreWindow).__KANDEV_E2E_STORE__;
        if (!store) throw new Error("E2E app store is unavailable");
        store.getState().setUpdateAvailableNotification({
          occurrence_id: "release-agent-options-v99.0.3",
          version: "v99.0.3",
          title: "Kandev update available",
          body: "Kandev v99.0.3 is available.",
        });
      });
      const toast = testPage.getByTestId("toast-message").filter({ hasText: "v99.0.3" });
      await expect(drawer.getByTestId("toast-message")).toHaveCount(0);
      await expect(toast).toBeVisible();
      await expect(testPage.getByTestId("toast-container")).toHaveAttribute("inert", "");
      const scrollRegion = drawer.getByTestId("agent-options-mobile-scroll");
      await expect(scrollRegion).toBeVisible();
      expect(
        await surface.locator("*").evaluateAll((elements) =>
          elements
            .filter((element) => {
              const overflowY = getComputedStyle(element).overflowY;
              return overflowY === "auto" || overflowY === "scroll";
            })
            .map((element) => element.getAttribute("data-testid")),
        ),
      ).toEqual(["agent-options-mobile-scroll"]);
      const footer = drawer.getByTestId("agent-options-mobile-footer");
      const footerBottomPadding = Number.parseFloat(
        await footer.evaluate((element) => getComputedStyle(element).paddingBottom),
      );
      expect(footerBottomPadding).toBeGreaterThanOrEqual(16);

      const switchTarget = drawer.getByTestId("agent-options-switch-target");
      const targetBox = await switchTarget.boundingBox();
      expect(targetBox).not.toBeNull();
      expect(targetBox!.width).toBeGreaterThanOrEqual(44);
      expect(targetBox!.height).toBeGreaterThanOrEqual(44);
      const preference = drawer.getByRole("switch", { name: SWITCH_LABEL });
      await expect(preference).toHaveAccessibleDescription(
        "Disabled profiles remain available on this page.",
      );
      await expect(preference).toHaveAttribute("aria-checked", "false");
      await switchTarget.tap();
      await expect(preference).toHaveAttribute("aria-checked", "true");
      await expect(drawer).toBeVisible();

      const rows = testPage.getByTestId("agent-profile-row");
      const disabledProfileRow = rows.filter({ hasText: profile.name });
      await expect(disabledProfileRow).toBeVisible();
      await expect(disabledProfileRow).toContainText("Disabled");
      expect(
        await testPage.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
      ).toBe(true);

      const done = drawer.getByRole("button", { name: "Done", exact: true });
      const doneBox = await done.boundingBox();
      expect(doneBox).not.toBeNull();
      expect(doneBox!.width).toBeGreaterThanOrEqual(44);
      expect(doneBox!.height).toBeGreaterThanOrEqual(44);
      await test.info().attach("agent-options-mobile-measurements.txt", {
        body: [
          `Options button: ${optionsBox!.height}px high`,
          `Switch target: ${targetBox!.width}x${targetBox!.height}px`,
          `Done button: ${doneBox!.height}px high`,
          `Drawer footer bottom padding: ${footerBottomPadding}px`,
        ].join("\n"),
      });
      await testPage.screenshot({ path: test.info().outputPath("agent-options-mobile.png") });
      await done.tap();
      await testPage.clock.resume();
      await expect(drawer).toBeHidden();
      await expect(trigger).toBeFocused();
      await toast.getByRole("button", { name: "Dismiss notification" }).tap();
      await expect(toast).toBeHidden();

      await selectAgentsPageMenuItem(testPage, "agent-options-trigger", { touch: true });
      await expect(drawer.getByRole("switch", { name: SWITCH_LABEL })).toHaveAttribute(
        "aria-checked",
        "true",
      );
      await drawer.getByRole("button", { name: "Done", exact: true }).tap();
      await testPage.reload();
      await expect(trigger).toBeVisible();
      await selectAgentsPageMenuItem(testPage, "agent-options-trigger", { touch: true });
      await expect(drawer.getByRole("switch", { name: SWITCH_LABEL })).toHaveAttribute(
        "aria-checked",
        "true",
      );
    } finally {
      await apiClient.deleteAgentProfile(profile.id);
    }
  });
});
