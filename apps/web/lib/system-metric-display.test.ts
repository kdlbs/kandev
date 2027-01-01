import { expect, it } from "vitest";
import { formatMetric } from "./system-metric-display";

it("keeps diagnostic units and hides unavailable readings even with a retained value", () => {
  const temperature = { id: "cpu_temp", label: "CPU", value: 42.24, unit: "°C", available: true };
  expect(formatMetric(temperature)).toBe("42.2°C");
  expect(formatMetric({ ...temperature, available: false })).toBe("-");
  expect(formatMetric({ ...temperature, id: "io_load", unit: "", value: 0 })).toBe("0");
});
