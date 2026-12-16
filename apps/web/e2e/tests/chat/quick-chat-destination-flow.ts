import type { Page } from "@playwright/test";
import type { AppState } from "../../../lib/state/store";
import type { Executor } from "../../../lib/types/http";
import { expect, test } from "../../fixtures/test-base";
import { openQuickChatSetup, selectAgentIfNeeded } from "./quick-chat-helpers";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";

async function setDestination(page: Page, type: "ssh" | "sprites" | "k8s", profiles: string[]) {
  await page.evaluate(
    ({ type, profiles }) => {
      const state = (
        window as Window & { __KANDEV_E2E_STORE__: { getState: () => AppState } }
      ).__KANDEV_E2E_STORE__.getState();
      const id = "destination-fixture";
      const fixture = {
        id,
        name: type === "k8s" ? "Cluster" : type.toUpperCase(),
        type,
        status: "active",
        profiles: profiles.map((name) => ({ id: name, name, executor_id: id, config: {} })),
      } as Executor;
      state.setExecutors([...state.executors.items.filter((e) => e.id !== id), fixture]);
      state.setWorkspaces(
        state.workspaces.items.map((w) =>
          w.id === state.workspaces.activeId ? { ...w, default_executor_id: id } : w,
        ),
      );
    },
    { type, profiles },
  );
}

export function destinationScenarios() {
  for (const disabled of [false, true]) {
    test(
      "repository destination " + (disabled ? "without host" : "with host"),
      async ({ testPage: page }) => {
        await page.route("**/api/v1/executor-availability", (route) =>
          route.fulfill({
            json: { effective: disabled ? { worktree: "administrator" } : {}, can_manage: false },
          }),
        );
        await page.route("**/api/v1/remote-credentials", (route) =>
          route.fulfill({ json: { auth_specs: [{ id: "mock-agent", methods: [] }] } }),
        );
        const dialog = await openQuickChatSetup(page);
        await selectAgentIfNeeded(dialog, page);
        await setDestination(page, disabled ? "sprites" : "ssh", []);
        const draft = dialog.getByTestId("task-description-input");
        await draft.fill("Check the selected branch.");
        await dialog.getByTestId("add-repository").click();
        await page.getByRole("option").first().click();
        await expect(dialog.getByTestId("branch-chip-trigger")).toContainText("main");
        const warning = dialog.getByTestId("quick-chat-destination-warning");
        await expect(warning).toContainText(
          disabled ? "No available environment" : "instead of SSH",
        );
        const send = dialog.getByTestId("quick-chat-send");
        if (disabled) await expect(send).toBeDisabled();
        else await expect(send).toBeEnabled();
        await warning.getByRole("button", { name: "Remove repository" }).click();
        await expect(warning).toBeHidden();
        await expect(draft).toHaveValue("Check the selected branch.");
        await setDestination(page, "k8s", ["Dev"]);
        await dialog.getByTestId("add-repository").click();
        await page.getByRole("option").first().click();
        const destination = dialog.getByTestId("quick-chat-destination");
        await expect(destination).toContainText("Cluster · Dev");
        await setDestination(page, "k8s", ["Dev", "Staging"]);
        await expect(send).toBeDisabled();
        await destination.click();
        await page.getByRole("option", { name: "Cluster · Staging" }).click();
        await expect(destination).toContainText("Staging");
        await assertNoDocumentHorizontalOverflow(page);
        await page.route("**/quick-chat", (route) =>
          route.fulfill({
            status: 400,
            json: {
              error_code: "quick_chat_creation_rejected",
              code: "quick_chat_executor_unavailable",
              error: "unavailable",
            },
          }),
        );
        const request = page.waitForRequest(
          (r) => r.method() === "POST" && r.url().endsWith("/quick-chat"),
        );
        await send.click();
        expect((await request).postDataJSON()).toMatchObject({
          executor_id: "destination-fixture",
          executor_profile_id: "Staging",
        });
        await expect(dialog.getByTestId("quick-chat-setup-error")).toBeVisible();
        await expect(draft).toHaveValue("Check the selected branch.");
        await setDestination(page, "k8s", ["Dev"]);
        await expect(send).toBeDisabled();
      },
    );
  }
}
