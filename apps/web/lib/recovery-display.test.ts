import { expect, it } from "vitest";
import {
  recoveryOutputText,
  recoveryEstimateOutputText,
  recoveryTurnText,
} from "./recovery-display";
const translate = (key: string, options?: Record<string, unknown>) =>
  options ? key + " " + options.minutes : key;
it.each([
  ["limited", "Limited"],
  ["journaled", "Journaled"],
  ["unavailable", "Unavailable"],
] as const)("distinguishes estimated and observed %s output", (state, suffix) => {
  expect(recoveryOutputText(state, translate)).toBe("task:recoveryOutput" + suffix);
  expect(recoveryEstimateOutputText(state, translate)).toBe("task:recoveryEstimateOutput" + suffix);
});
it("keeps the paused work state distinct from a completed state", () => {
  expect(recoveryTurnText("paused", translate)).toBe("task:recoveryTurnPaused");
  expect(recoveryTurnText("completed", translate)).toBe("task:recoveryTurnCompleted");
});
