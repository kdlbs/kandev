import { act, cleanup, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { StateProvider, useAppStoreApi } from "@/components/state-provider";
import type { AppState } from "@/lib/state/store";
import type { EnvironmentSetupTask } from "@/lib/api/domains/environment-setup-api";
import { SetupTaskLinks } from "./setup-task-links";

const { listEnvironmentSetupTasks } = vi.hoisted(() => ({ listEnvironmentSetupTasks: vi.fn() }));
vi.mock("@/lib/api/domains/environment-setup-api", () => ({ listEnvironmentSetupTasks }));

const TASK: EnvironmentSetupTask = {
  task_id: "task-1",
  executor_profile_id: "profile-1",
  title: "Environment setup: sprites",
  stage: "agent",
};
const LINK = "environment-setup-task-link-task-1";

let store: ReturnType<typeof useAppStoreApi>;
function StoreProbe() {
  store = useAppStoreApi();
  return null;
}

function renderLinks(environmentSetup = true) {
  const initialState = {
    features: { environmentSetup },
    workspaces: { activeId: "ws-1", items: [] },
  } as unknown as Partial<AppState>;
  return render(
    <StateProvider initialState={initialState}>
      <StoreProbe />
      <SetupTaskLinks />
      <SetupTaskLinks />
    </StateProvider>,
  );
}

beforeEach(() => {
  listEnvironmentSetupTasks.mockReset();
});
afterEach(cleanup);

describe("SetupTaskLinks", () => {
  it("links to the active setup task and shares one read between surfaces", async () => {
    listEnvironmentSetupTasks.mockResolvedValue({ tasks: [TASK] });
    renderLinks();
    const links = await screen.findAllByTestId(LINK);
    expect(links).toHaveLength(2);
    expect(links[0].getAttribute("href")).toBe("/t/task-1");
    expect(links[0].textContent).toContain("Agent setup");
    expect(screen.getAllByText("Agent setup")[0].className).toContain("sr-only");
    expect(listEnvironmentSetupTasks).toHaveBeenCalledTimes(1);
  });

  it("follows a setup update and disappears when the setup ends", async () => {
    listEnvironmentSetupTasks
      .mockResolvedValueOnce({ tasks: [TASK] })
      .mockResolvedValueOnce({ tasks: [{ ...TASK, stage: "review" }] })
      .mockResolvedValue({ tasks: [] });
    renderLinks();
    await screen.findAllByTestId(LINK);

    act(() => store.getState().invalidateEnvironmentSetup("profile-1"));
    await waitFor(() => expect(screen.getAllByText("Your review")).toHaveLength(2));
    expect(screen.getAllByText("Your review")[0].className).not.toContain("sr-only");

    act(() => store.getState().invalidateEnvironmentSetup("profile-1"));
    await waitFor(() => expect(screen.queryByTestId(LINK)).toBeNull());
  });

  it("does not repeat a failed read until the next update", async () => {
    listEnvironmentSetupTasks.mockImplementation(async () => {
      throw new Error("offline");
    });
    renderLinks();
    await waitFor(() =>
      expect(store.getState().environmentSetup.tasksByWorkspaceId["ws-1"]?.loading).toBe(false),
    );
    expect(listEnvironmentSetupTasks).toHaveBeenCalledTimes(1);
  });

  it("reads nothing while the feature is off", () => {
    renderLinks(false);
    expect(listEnvironmentSetupTasks).not.toHaveBeenCalled();
  });
});
