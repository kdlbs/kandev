import { afterEach, expect, it, vi } from "vitest";
import { createAppStore } from "@/lib/state/store";
import { bindTaskViewPreferences } from "./task-view-preferences";

afterEach(() => vi.unstubAllGlobals());

it("restores browser presentation choices and isolates corrupt preferences", () => {
  const data = new Map<string, string>();
  vi.stubGlobal("localStorage", {
    getItem: (key: string) => data.get(key) ?? null,
    setItem: (key: string, value: string) => data.set(key, value),
  });
  function open(id: string) {
    const store = createAppStore();
    store.setState((s) => ({ workspaces: { ...s.workspaces, activeId: id } }));
    bindTaskViewPreferences(store, id);
    return store;
  }
  const store = open("one");
  store.getState().setTaskSortField("title");
  store.getState().setTaskSortDir("asc");
  store.getState().setTaskGroupBy("project");
  expect(open("one").getState().office.tasks).toMatchObject({
    sortField: "title",
    sortDir: "asc",
    groupBy: "project",
  });
  data.set("kandev-office-task-view-v1-two", "bad json");
  expect(open("two").getState().office.tasks).toMatchObject({
    sortField: "updated",
    sortDir: "desc",
  });
});
