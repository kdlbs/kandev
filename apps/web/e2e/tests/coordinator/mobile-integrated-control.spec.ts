import { test } from "../../fixtures/test-base";
import {
  controlNavigationCases,
  controlPhoneGeometryCase,
  controlCircuitCases,
  workspaceRecentActivityCase,
} from "./integrated-control-helpers";

test.describe("Integrated control phone", () => {
  controlNavigationCases(true);
  workspaceRecentActivityCase(true);
  controlCircuitCases();
  controlPhoneGeometryCase();
});
