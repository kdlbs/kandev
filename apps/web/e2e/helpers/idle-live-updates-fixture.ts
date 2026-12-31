import { expect, type Locator, type Page } from "@playwright/test";
import type { SeedData } from "../fixtures/test-base";
import {
  approvePendingCanvas,
  canvasHref,
  promoteCanvas,
  readCanvasFeature,
  removeCanvas,
  seedTaskCanvas,
  type CanvasRecord,
} from "../tests/canvas/canvas-fixture";
import type { ApiClient } from "./api-client";
import { restoreSidebarLayout } from "./sidebar-layout";

export const PINNED_CANVAS_SHORTCUT_ID = "pinned-canvas";
export const PINNED_AUTOMATION_SHORTCUT_ID = "pinned-automation";
export const PINNED_CANVAS_TEST_ID = `sidebar-shortcut-${PINNED_CANVAS_SHORTCUT_ID}`;
export const PINNED_AUTOMATION_TEST_ID = `sidebar-shortcut-${PINNED_AUTOMATION_SHORTCUT_ID}`;

export type IdleSurfaceFixture = {
  pinnedAutomation: { id: string; name: string };
  canvas: CanvasRecord;
  target: {
    automationId: string;
    automationName: string;
    canvasId: string;
    canvasTitle: string;
    canvasHref: string;
  };
  cleanup: () => Promise<void>;
};

type PinMonitorWindow = Window & {
  __kandevIdlePinMonitor?: {
    violations: string[];
    disconnect: () => void;
  };
};

type PinMonitorExpectation = {
  canvasTitle: string;
  canvasHref: string;
  automationName: string;
};

type PinMonitorOptions = {
  scopeTestId: string;
  canvasTestId: string;
  automationTestId: string;
  expected: PinMonitorExpectation;
};

type PinnedLayoutNode = {
  id: string;
  kind: "builtin" | "shortcuts";
  visible: boolean;
  destination_id?: string;
  name?: string;
  shortcuts?: Array<{
    id: string;
    target: { kind: "automation" | "canvas"; id: string };
  }>;
};

function pinnedLayoutNodes(automationId: string, canvasId: string): PinnedLayoutNode[] {
  return [
    { id: "home", kind: "builtin", visible: true, destination_id: "home" },
    { id: "new-task", kind: "builtin", visible: true, destination_id: "new_task" },
    { id: "automations", kind: "builtin", visible: true, destination_id: "automations" },
    { id: "canvases", kind: "builtin", visible: true, destination_id: "canvases" },
    { id: "integrations", kind: "builtin", visible: true, destination_id: "integrations" },
    {
      id: "pinned",
      kind: "shortcuts",
      visible: true,
      name: "Pinned",
      shortcuts: [
        {
          id: PINNED_AUTOMATION_SHORTCUT_ID,
          target: { kind: "automation", id: automationId },
        },
        { id: PINNED_CANVAS_SHORTCUT_ID, target: { kind: "canvas", id: canvasId } },
      ],
    },
  ];
}

export async function createLiveAutomation(
  apiClient: ApiClient,
  seedData: SeedData,
  name: string,
): Promise<string> {
  const created = await apiClient.wsRequest<{ id: string }>("automation.create", {
    workspace_id: seedData.workspaceId,
    name,
    enabled: true,
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
    agent_profile_id: seedData.agentProfileId,
    repository_mode: "none",
    prompt: "Check live updates",
  });
  return created.id;
}

async function savePinnedLayout(
  apiClient: ApiClient,
  workspaceId: string,
  automationId: string,
  canvasId: string,
): Promise<void> {
  const current = await apiClient.getUserSettings();
  const expectedRevision =
    current.settings.sidebar_layouts_by_workspace?.[workspaceId]?.revision ?? 0;
  await apiClient.saveUserSettings({
    sidebar_layout_state: {
      workspace_id: workspaceId,
      expected_revision: expectedRevision,
      layout: {
        version: 1,
        revision: expectedRevision,
        nodes: pinnedLayoutNodes(automationId, canvasId),
      },
    },
  });
}

/**
 * Loads one active workspace canvas and one automation, and pins both in the
 * saved navigation surface. The canvas is created through the real authoring
 * and promotion flow with no capabilities, so no permission review is needed.
 */
export async function seedIdleSurfaceFixture(
  page: Page,
  apiClient: ApiClient,
  seedData: SeedData,
): Promise<IdleSurfaceFixture> {
  expect(await readCanvasFeature(apiClient)).toBe(true);
  const previousSettings = await apiClient.getUserSettings();
  const previousLayout =
    previousSettings.settings.sidebar_layouts_by_workspace?.[seedData.workspaceId];
  const pinnedAutomation = await apiClient.seedAutomation({
    workspaceId: seedData.workspaceId,
    name: "Pinned automation",
    workflowId: seedData.workflowId,
    workflowStepId: seedData.startStepId,
  });
  const seeded = await seedTaskCanvas(page, apiClient, seedData, "api", { noPermissions: true });
  let workspaceCanvas: CanvasRecord | null = null;
  try {
    const activeRelease = seeded.canvas.pending_release
      ? await approvePendingCanvas(apiClient, seeded.canvas)
      : seeded.canvas;
    workspaceCanvas = await promoteCanvas(apiClient, activeRelease);
    await savePinnedLayout(
      apiClient,
      seedData.workspaceId,
      pinnedAutomation.id,
      workspaceCanvas.id,
    );
  } catch (error) {
    await removeCanvas(apiClient, seeded.canvas.id).catch(() => undefined);
    await apiClient
      .wsRequest("automation.delete", { id: pinnedAutomation.id })
      .catch(() => undefined);
    throw error;
  }

  const canvas = workspaceCanvas;
  return {
    pinnedAutomation,
    canvas,
    target: {
      automationId: pinnedAutomation.id,
      automationName: pinnedAutomation.name,
      canvasId: canvas.id,
      canvasTitle: canvas.title,
      canvasHref: canvasHref(canvas.id),
    },
    cleanup: async () => {
      await removeCanvas(apiClient, canvas.id).catch(() => undefined);
      await apiClient
        .wsRequest("automation.delete", { id: pinnedAutomation.id })
        .catch(() => undefined);
      await restoreSidebarLayout(apiClient, seedData.workspaceId, previousLayout).catch(
        () => undefined,
      );
    },
  };
}

export async function expectPinnedNavigationReady(
  root: Locator,
  target: IdleSurfaceFixture["target"],
): Promise<void> {
  const canvasPin = root.getByTestId(PINNED_CANVAS_TEST_ID);
  await expect(canvasPin).toHaveCount(1);
  await expect(canvasPin).toHaveAttribute("href", target.canvasHref);
  await expect(canvasPin).toHaveAttribute("aria-label", target.canvasTitle);
  await expect(canvasPin).not.toHaveAttribute("aria-disabled", "true");

  const automationPin = root.getByTestId(PINNED_AUTOMATION_TEST_ID);
  await expect(automationPin).toHaveCount(1);
  await expect(automationPin).toHaveAttribute("aria-label", target.automationName);
  const indicator = automationPin.getByTestId("sidebar-shortcut-activity-indicator");
  await expect(indicator).toHaveCount(1);
  await expect(indicator).toHaveAttribute("data-state", "idle");
}

/** Observes pinned shortcut DOM through every mutation until stopped. */
export async function installPinFlashMonitor(
  page: Page,
  options: PinMonitorOptions,
): Promise<{ stop: () => Promise<string[]> }> {
  await page.evaluate(({ scopeTestId, canvasTestId, automationTestId, expected }) => {
    const monitorWindow = window as unknown as PinMonitorWindow;
    monitorWindow.__kandevIdlePinMonitor?.disconnect();
    const root = document.querySelector(`[data-testid="${scopeTestId}"]`);
    if (!root) throw new Error(`pin monitor scope not found: ${scopeTestId}`);
    const violations: string[] = [];
    const seen = new Set<string>();
    const record = (message: string) => {
      if (seen.has(message)) return;
      seen.add(message);
      violations.push(message);
    };
    const sampleCanvas = () => {
      const canvasPin = root.querySelector(`[data-testid="${canvasTestId}"]`);
      if (!canvasPin) {
        record("pinned canvas shortcut is missing");
      } else {
        const label = canvasPin.getAttribute("aria-label");
        const disabled = canvasPin.getAttribute("aria-disabled");
        const href = canvasPin.getAttribute("href");
        if (
          canvasPin.tagName !== "A" ||
          disabled === "true" ||
          label !== expected.canvasTitle ||
          href !== expected.canvasHref
        ) {
          record(
            `pinned canvas unavailable: tag=${canvasPin.tagName} label=${JSON.stringify(
              label,
            )} aria-disabled=${disabled} href=${JSON.stringify(href)}`,
          );
        }
      }
    };
    const sampleAutomation = () => {
      const automationPin = root.querySelector(`[data-testid="${automationTestId}"]`);
      if (!automationPin) {
        record("pinned automation shortcut is missing");
        return;
      }
      const label = automationPin.getAttribute("aria-label");
      const disabled = automationPin.getAttribute("aria-disabled");
      const indicator = automationPin.querySelector(
        '[data-testid="sidebar-shortcut-activity-indicator"]',
      );
      const state = indicator?.getAttribute("data-state") ?? null;
      const title = indicator?.getAttribute("title") ?? "";
      if (
        automationPin.tagName !== "A" ||
        disabled === "true" ||
        label !== expected.automationName ||
        !state ||
        state === "unknown" ||
        /unknown|failed/i.test(title)
      ) {
        record(
          `pinned automation unavailable or unknown: tag=${automationPin.tagName} label=${JSON.stringify(
            label,
          )} state=${JSON.stringify(state)} title=${JSON.stringify(title)}`,
        );
      }
    };
    const sample = () => {
      sampleCanvas();
      sampleAutomation();
    };
    const observer = new MutationObserver(sample);
    observer.observe(root, {
      subtree: true,
      childList: true,
      characterData: true,
      attributes: true,
      attributeFilter: ["aria-label", "aria-disabled", "data-state", "href", "title"],
    });
    sample();
    monitorWindow.__kandevIdlePinMonitor = {
      violations,
      disconnect: () => {
        observer.disconnect();
        delete monitorWindow.__kandevIdlePinMonitor;
      },
    };
  }, options);

  return {
    stop: () =>
      page.evaluate(() => {
        const monitorWindow = window as unknown as PinMonitorWindow;
        const monitor = monitorWindow.__kandevIdlePinMonitor;
        if (!monitor) return [];
        const violations = [...monitor.violations];
        monitor.disconnect();
        return violations;
      }),
  };
}
