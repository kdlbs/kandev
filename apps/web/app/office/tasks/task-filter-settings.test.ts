import { afterEach, expect, it, vi } from "vitest";
import { updateUserSettings } from "@/lib/api/domains/settings-api";
import { createAppStore } from "@/lib/state/store";
import type { UserSettingsResponse } from "@/lib/types/http-user-settings";
import { workspaceId } from "@/lib/types/ids";
import { importLegacyTaskFilters } from "./task-filter-settings";

vi.mock("@/lib/api/domains/settings-api", () => ({ updateUserSettings: vi.fn() }));

afterEach(() => {
  vi.resetAllMocks();
  vi.unstubAllGlobals();
});

it("preserves the legacy filters until the backend confirms the workspace record", async () => {
  const store = createAppStore();
  const response = Promise.withResolvers<UserSettingsResponse>();
  const key = "kandev-tasks-filters-office";
  const removeItem = vi.fn();
  vi.stubGlobal("localStorage", {
    getItem: vi.fn(() => JSON.stringify({ projectIds: ["legacy"], search: "transient" })),
    removeItem,
  });
  vi.mocked(updateUserSettings).mockReturnValue(response.promise);
  const importing = importLegacyTaskFilters(store, "office");
  await vi.waitFor(() =>
    expect(updateUserSettings).toHaveBeenCalledWith({
      office_task_filters: expect.objectContaining({
        workspace_id: "office",
        project_ids: ["legacy"],
        import_if_absent: true,
      }),
    }),
  );
  expect(removeItem).not.toHaveBeenCalled();
  expect(store.getState().userSettings.officeTaskFiltersByWorkspace).toEqual({});

  response.resolve({
    settings: {
      user_id: "user",
      workspace_id: workspaceId("office"),
      repository_ids: [],
      revision: 1,
      updated_at: "2026-01-01T00:00:00Z",
      office_task_filters_by_workspace: { office: {} },
    },
  });
  await importing;

  expect(store.getState().userSettings.officeTaskFiltersByWorkspace).toEqual({ office: {} });
  expect(removeItem).toHaveBeenCalledWith(key);
  expect(importLegacyTaskFilters(store, "office")).toBeUndefined();
  expect(updateUserSettings).toHaveBeenCalledTimes(1);
});
