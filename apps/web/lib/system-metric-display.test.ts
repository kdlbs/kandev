import { expect, it } from "vitest";
import { deriveMeterPreset, formatMetric, resolveMetricDisplay } from "./system-metric-display";

it("keeps diagnostic units and hides unavailable readings even with a retained value", () => {
  const temperature = { id: "cpu_temp", label: "CPU", value: 42.24, unit: "°C", available: true };
  expect(formatMetric(temperature)).toBe("42.2°C");
  expect(formatMetric({ ...temperature, available: false })).toBe("-");
  expect(formatMetric({ ...temperature, id: "io_load", unit: "", value: 0 })).toBe("0");
});

// @covers AC-PLATFORM-RESOURCES-003.5
it("resolves values on by default and derives presets from stored values", () => {
  expect(resolveMetricDisplay(undefined)).toMatchObject({
    indicator: "labels",
    rings: true,
    values: true,
  });
  expect(resolveMetricDisplay({ simplified: true })).toMatchObject({
    indicator: "icons",
    rings: false,
    values: true,
  });
  expect(resolveMetricDisplay({ indicator: "none", rings: true, values: false })).toMatchObject({
    indicator: "none",
    rings: true,
    values: false,
  });
  expect(deriveMeterPreset({ indicator: "none", rings: true, values: false })).toBe("minimal");
  expect(deriveMeterPreset({ indicator: "labels", rings: true, values: true })).toBe("standard");
  expect(deriveMeterPreset({ indicator: "icons", rings: false, values: true })).toBe("numbers");
  expect(deriveMeterPreset({ simplified: true })).toBe("numbers");
  expect(deriveMeterPreset({ indicator: "icons", rings: true, values: true })).toBe("custom");
  expect(deriveMeterPreset({ indicator: "labels", rings: true, values: false })).toBe("custom");
});
