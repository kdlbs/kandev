import { describe, expect, it } from "vitest";
import {
  appWrittenWorkflowUrlState,
  isAppWrittenWorkflowUrl,
  routeOverrideWorkflowId,
} from "./workflow-selection-url";

// @covers AC-UI-BOARD-MULTI-SELECT-FILTERS-003.8
describe("workflow selection URL marker", () => {
  it("treats an unmarked workflowId as a route override", () => {
    expect(routeOverrideWorkflowId("wf", {})).toBe("wf");
    expect(routeOverrideWorkflowId("wf", null)).toBe("wf");
  });

  it("does not treat an app-written workflowId as an override, and survives a reload state", () => {
    const state = appWrittenWorkflowUrlState({ position: 3 });
    expect(state).toMatchObject({ position: 3 });
    expect(isAppWrittenWorkflowUrl(state)).toBe(true);
    expect(routeOverrideWorkflowId("wf", state)).toBeNull();
  });

  it("returns null without a parameter", () => {
    expect(routeOverrideWorkflowId(null, {})).toBeNull();
  });
});
