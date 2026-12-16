import { test } from "../../fixtures/test-base";
import {
  controlNavigationCases,
  controlPhoneGeometryCase,
  controlCircuitCases,
  workspaceRecentActivityCase,
} from "./integrated-control-helpers";
import {
  kanbanOverviewOfficeScopeCase,
  kanbanOverviewAttentionAndRunningCase,
  kanbanOverviewQuietAndFailureCase,
} from "./kanban-overview-helpers";

test.describe("Integrated control desktop", () => {
  controlNavigationCases(false);
  kanbanOverviewOfficeScopeCase(false);
  kanbanOverviewAttentionAndRunningCase(false);
  kanbanOverviewQuietAndFailureCase(false);
  workspaceRecentActivityCase(false);
  controlCircuitCases();
});
test.describe("Integrated control narrow fine pointer", () => {
  test.beforeEach(async ({ testPage }) => {
    await testPage.setViewportSize({ width: 765, height: 720 });
  });
  controlPhoneGeometryCase();
});
