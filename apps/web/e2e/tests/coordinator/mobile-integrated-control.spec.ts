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

test.describe("Integrated control phone", () => {
  controlNavigationCases(true);
  kanbanOverviewOfficeScopeCase(true);
  kanbanOverviewAttentionAndRunningCase(true);
  kanbanOverviewQuietAndFailureCase(true);
  workspaceRecentActivityCase(true);
  controlCircuitCases();
  controlPhoneGeometryCase();
});
