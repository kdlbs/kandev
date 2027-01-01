import { describe, expect, it } from "vitest";
import { APP_DESTINATIONS, homeDestinationHref } from "./core-destinations";
import { workspaceHomeHref, workspaceStartPageHref } from "./workspace-home";
import type { StartupPage } from "@/lib/types/http-user-settings";

const WORKSPACE_ID = "ws/2&x";
const CARD_ID = "card/a";
const ENCODED_WORKSPACE_ID = "ws%2F2%26x";
const OVERVIEW_HOME_HREF = "/?home=overview";

// @covers AC-UI-WORKSPACE-APPS-001.1
// @covers AC-UI-TASK-LISTING-DISPLAY-PREFERENCES-003.4, 003.6, 003.7
describe("Home destination defaults", () => {
  it.each<StartupPage>(["task_overview", "last_task", "threads"])(
    "preserves the palette exception for %s",
    (startupPage) => {
      const home = APP_DESTINATIONS.find((destination) => destination.id === "home");
      const href = home?.palette?.href;
      if (typeof href !== "function") throw new Error("Missing palette Home href");
      const workspaceId = WORKSPACE_ID;
      expect(href({ workspaceId, inOffice: false, startupPage })).toBe(
        startupPage === "threads"
          ? `/threads?workspace=${ENCODED_WORKSPACE_ID}`
          : OVERVIEW_HOME_HREF,
      );
      expect(href({ workspaceId, inOffice: true, startupPage })).toBe(
        startupPage === "threads"
          ? `/office?workspaceId=${ENCODED_WORKSPACE_ID}`
          : OVERVIEW_HOME_HREF,
      );
    },
  );

  it.each<StartupPage>(["task_overview", "last_task", "threads"])(
    "preserves Office and no-workspace fallback for %s",
    (startupPage) => {
      expect(workspaceHomeHref({ id: "office/1", office_workflow_id: "wf" }, startupPage)).toBe(
        "/office?workspaceId=office%2F1",
      );
      expect(workspaceHomeHref(undefined, startupPage)).toBe(OVERVIEW_HOME_HREF);
    },
  );

  it.each<StartupPage>(["task_overview", "last_task", "threads"])(
    "shares workspace-aware policy with the manifest for %s",
    (startupPage) => {
      const expected =
        startupPage === "threads"
          ? `/threads?workspace=${ENCODED_WORKSPACE_ID}`
          : `${OVERVIEW_HOME_HREF}&workspaceId=${ENCODED_WORKSPACE_ID}`;
      expect(workspaceHomeHref({ id: WORKSPACE_ID }, startupPage)).toBe(expected);
      expect(homeDestinationHref({ workspaceId: WORKSPACE_ID, inOffice: false, startupPage })).toBe(
        expected,
      );
      expect(homeDestinationHref({ workspaceId: WORKSPACE_ID, inOffice: true, startupPage })).toBe(
        `/office?workspaceId=${ENCODED_WORKSPACE_ID}`,
      );
    },
  );
});

it("opens a saved page from workspace entry points while preserving explicit returns", () => {
  const workspace = { id: WORKSPACE_ID };
  expect(workspaceHomeHref(workspace, "threads", undefined, true, CARD_ID)).toBe(
    `/pages/${encodeURIComponent(CARD_ID)}?workspaceStart=1`,
  );
  expect(workspaceHomeHref(workspace, "threads", "/tasks?workspace=explicit", true, CARD_ID)).toBe(
    "/tasks?workspace=explicit",
  );
  expect(workspaceHomeHref(undefined, "threads", undefined, true, CARD_ID)).toBe(
    OVERVIEW_HOME_HREF,
  );
});

it("keeps Home affordances on the real Home when a saved page exists", () => {
  expect(
    homeDestinationHref({
      workspaceId: WORKSPACE_ID,
      startupPage: "threads",
      inOffice: false,
      kanbanOff: true,
      startPageId: CARD_ID,
    }),
  ).toBe(`/?workspaceId=${ENCODED_WORKSPACE_ID}&workspaceStart=home`);
});

it("opens a saved page only for a plain workspace root visit", () => {
  expect(workspaceStartPageHref(CARD_ID, "/", new URLSearchParams("workspaceId=ws-1"))).toBe(
    `/pages/${encodeURIComponent(CARD_ID)}?workspaceStart=1`,
  );
  expect(
    workspaceStartPageHref(CARD_ID, "/", new URLSearchParams("workspaceStart=home")),
  ).toBeNull();
  expect(workspaceStartPageHref(CARD_ID, "/", new URLSearchParams("home=overview"))).toBeNull();
  expect(workspaceStartPageHref(CARD_ID, "/", new URLSearchParams("taskId=task-1"))).toBeNull();
  expect(workspaceStartPageHref(CARD_ID, "/", new URLSearchParams("workflowId=wf-1"))).toBeNull();
  expect(workspaceStartPageHref(CARD_ID, "/settings", new URLSearchParams())).toBeNull();
});
