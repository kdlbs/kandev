import { render } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Trend } from "./usage-graphics";

const END = 1_000_000_000;

function linePath(windowMs: number) {
  const { container } = render(
    <Trend
      data={{
        points: [
          { time: END - windowMs, value: 1 },
          { time: END, value: 1 },
        ],
        end: END,
        windowMs,
      }}
      max={1}
      tone="text-sky-500"
    />,
  );
  return container.querySelector('path[fill="none"]')?.getAttribute("d");
}

describe("Trend", () => {
  it.each([1, 15])("spreads a %i minute window across the whole width", (minutes) => {
    expect(linePath(minutes * 60_000)).toBe("M0.00,2.00L100.00,2.00");
  });
});
