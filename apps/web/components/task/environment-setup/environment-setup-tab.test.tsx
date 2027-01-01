import { act, cleanup, render, screen } from "@testing-library/react";
import type { IDockviewPanelHeaderProps } from "dockview-react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const setup = vi.hoisted(() => ({
  value: { available: true, snapshot: {} as Record<string, unknown> },
}));

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: unknown) => unknown) =>
    selector({ tasks: { activeTaskId: "task-1" } }),
}));
vi.mock("dockview-react", () => ({ DockviewDefaultTab: () => null }));
vi.mock("@/components/task/use-tab-maximize", () => ({
  useTabMaximizeOnDoubleClick: () => vi.fn(),
}));
vi.mock("./use-environment-setup-task", () => ({ useTaskEnvironmentSetup: () => setup.value }));

import { EnvironmentSetupTab } from "./environment-setup-tab";

const INDICATOR = "environment-setup-tab-indicator";

function renderTab(isVisible: boolean) {
  let listener: (event: { isVisible: boolean }) => void = () => {};
  const api = {
    isVisible,
    onDidVisibilityChange: (next: typeof listener) => {
      listener = next;
      return { dispose: () => {} };
    },
  };
  render(<EnvironmentSetupTab {...({ api } as unknown as IDockviewPanelHeaderProps)} />);
  return { setVisible: (value: boolean) => act(() => listener({ isVisible: value })) };
}

describe("EnvironmentSetupTab", () => {
  beforeEach(() => {
    setup.value = { available: true, snapshot: { open_revision: { id: "rev-1" } } };
  });
  afterEach(cleanup);

  it("marks a hidden proposal until the user opens the tab", () => {
    const tab = renderTab(false);
    expect(screen.getByTestId(INDICATOR)).toBeTruthy();
    tab.setVisible(true);
    expect(screen.queryByTestId(INDICATOR)).toBeNull();
  });

  it.each([
    ["there is no proposal", { available: true, snapshot: {} }],
    [
      "the clean check is running",
      {
        available: true,
        snapshot: { open_revision: { id: "rev-1" }, latest_check: { status: "running" } },
      },
    ],
    [
      "the setup belongs to another task",
      { available: false, snapshot: { open_revision: { id: "rev-1" } } },
    ],
  ])("stays quiet when %s", (_label, value) => {
    setup.value = value;
    renderTab(false);
    expect(screen.queryByTestId(INDICATOR)).toBeNull();
  });
});
