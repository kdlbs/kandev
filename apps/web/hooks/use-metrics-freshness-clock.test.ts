import { renderHook } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { useMetricsFreshnessClock } from "./use-metrics-freshness-clock";

const START = Date.parse("2026-01-01T00:00:00Z");
const observation = (at: number) => [{ timestamp: new Date(at).toISOString(), intervalSeconds: 2 }];

describe("useMetricsFreshnessClock", () => {
  beforeEach(() => vi.useFakeTimers({ now: START }));
  afterEach(() => vi.useRealTimers());

  it("is never behind a newly received observation, even on its first render", () => {
    const renders: Array<{ now: number; observed: number }> = [];
    const { rerender } = renderHook(
      ({ observed }) => {
        const now = useMetricsFreshnessClock(observation(observed));
        renders.push({ now, observed });
      },
      { initialProps: { observed: START } },
    );
    vi.setSystemTime(START + 1900);
    rerender({ observed: START + 1900 });

    expect(renders.filter(({ now, observed }) => now < observed)).toEqual([]);
  });
});
