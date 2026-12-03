import { expect, type Page } from "@playwright/test";
import type { ApiClient } from "./api-client";

export const INTEGRATION_ID = "e2e-integration";
export const INTEGRATION_NODE = "plugin:kandev-plugin-e2e:e2e-integration";
export const INTEGRATION_LINK = "plugin-nav-item-e2e-integration";
export const SHORTCUT_CATALOG_GROUP_ID = "catalog-targets";

/** Soft-navigates the loaded SPA so plugin in-memory state survives. */
export async function navigateInApp(page: Page, path: string) {
  await page.evaluate((href) => {
    window.history.pushState({}, "", href);
    window.dispatchEvent(new Event("kandev:navigation"));
  }, path);
}

export async function setIntegrationVisibility(
  api: ApiClient,
  workspaceId: string,
  visible: boolean,
  parent = false,
) {
  const { settings } = await api.getUserSettings();
  const saved = settings.sidebar_layouts_by_workspace![workspaceId];
  const nodes = [...saved.nodes];
  if (!parent && !nodes.some((node) => node.id === INTEGRATION_NODE)) {
    nodes.push({ id: INTEGRATION_NODE, kind: "plugin", visible, destination_id: INTEGRATION_NODE });
  }
  await api.saveUserSettings({
    sidebar_layout_state: {
      workspace_id: workspaceId,
      expected_revision: saved.revision,
      layout: {
        ...saved,
        nodes: nodes.map((node) =>
          node.id === (parent ? "integrations" : INTEGRATION_NODE) ? { ...node, visible } : node,
        ),
      },
    },
  });
}

export async function pinIntegration(api: ApiClient, workspaceId: string) {
  const { settings } = await api.getUserSettings();
  const saved = settings.sidebar_layouts_by_workspace![workspaceId];
  await api.saveUserSettings({
    sidebar_layout_state: {
      workspace_id: workspaceId,
      expected_revision: saved.revision,
      layout: {
        ...saved,
        nodes: [
          ...saved.nodes,
          {
            id: "pinned-integrations",
            kind: "shortcuts",
            visible: true,
            name: "Pinned integrations",
            shortcuts: [
              { id: "pinned-link", target: { kind: "destination", id: INTEGRATION_NODE } },
            ],
          },
        ],
      },
    },
  });
}

/** Adds an empty shortcut group so the Settings picker can be exercised. */
export async function addShortcutCatalogGroup(api: ApiClient, workspaceId: string) {
  const { settings } = await api.getUserSettings();
  const saved = settings.sidebar_layouts_by_workspace![workspaceId];
  if (saved.nodes.some((node) => node.id === SHORTCUT_CATALOG_GROUP_ID)) return;
  await api.saveUserSettings({
    sidebar_layout_state: {
      workspace_id: workspaceId,
      expected_revision: saved.revision,
      layout: {
        ...saved,
        nodes: [
          ...saved.nodes,
          {
            id: SHORTCUT_CATALOG_GROUP_ID,
            kind: "shortcuts",
            visible: true,
            name: "Catalog targets",
            shortcuts: [],
          },
        ],
      },
    },
  });
}

/** Publishes one workspace's integration state from the fixture Settings page. */
export async function publishIntegrationState(page: Page, workspaceId: string, enabled: boolean) {
  await navigateInApp(
    page,
    `/settings/workspaces/${encodeURIComponent(workspaceId)}/integrations/${INTEGRATION_ID}`,
  );
  await page
    .getByTestId(enabled ? "fixture-integration-enable" : "fixture-integration-disable")
    .click();
  await expect(page.getByTestId("fixture-integration-state")).toHaveText(
    enabled ? "enabled" : "disabled",
  );
}

/** Turns the existing hide-disabled navigation preference on or off and saves it. */
export async function setHideDisabledIntegrationPreference(page: Page, enabled: boolean) {
  await navigateInApp(page, "/settings/integrations");
  const toggle = page.locator("#hide-disabled-integrations-in-nav");
  if ((await toggle.getAttribute("aria-checked")) === String(enabled)) return;
  await toggle.click();
  await expect(toggle).toHaveAttribute("aria-checked", String(enabled));
  await page
    .getByTestId("settings-floating-save")
    .getByRole("button", { name: "Save changes" })
    .click();
  await expect(page.getByTestId("settings-floating-save")).not.toBeVisible();
}

export async function openIntegrationShortcutPicker(page: Page, query: string) {
  await navigateInApp(page, "/settings/sidebar");
  const group = page.getByTestId(`sidebar-layout-node-${SHORTCUT_CATALOG_GROUP_ID}`);
  await group.getByRole("button", { name: "Add shortcut", exact: true }).click();
  const picker = page.getByRole("dialog", { name: "Add shortcut" });
  await picker.getByRole("textbox", { name: "Search shortcuts" }).fill(query);
  return picker;
}
