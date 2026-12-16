import { expect, it } from "vitest";
import {
  recoveryOutputText,
  recoveryEstimateOutputText,
  recoveryOfflineLimitText,
  recoveryCancellationText,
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
it("keeps unavailable limits and cancellation distinct from a confirmed pause", () => {
  for (const value of [null, undefined, 0, -1, 1.5])
    expect(recoveryOfflineLimitText(value, translate)).toBe("task:recoveryOfflineLimitUnknown");
  expect(recoveryOfflineLimitText(30, translate)).toBe("task:recoveryOfflineLimitValue 30");
  expect(recoveryCancellationText(undefined, translate)).toBe("task:recoveryCancellationUnknown");
  expect(recoveryTurnText("paused", translate)).toBe("task:recoveryTurnPaused");
});
