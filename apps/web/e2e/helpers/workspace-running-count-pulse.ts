import { expect, type Locator, type Page } from "@playwright/test";

type Box = { x: number; y: number; width: number; height: number };

type PulseSample = {
  halo: Box;
  haloOpacity: number;
  slot: Box;
  dot: Box;
  badge: Box;
  count: Box;
  control: Box;
  header: Box;
};

type PulseObservation = {
  animation: {
    name: string;
    duration: number;
    iterations: string;
    timingFunction: string;
  };
  start: PulseSample;
  peak: PulseSample;
  returned: PulseSample;
};

export const RUNNING_COUNT_PULSE_DURATION_MS = 2000;

function expectSameBox(actual: Box, expected: Box): void {
  expect(actual.x).toBeCloseTo(expected.x, 1);
  expect(actual.y).toBeCloseTo(expected.y, 1);
  expect(actual.width).toBeCloseTo(expected.width, 1);
  expect(actual.height).toBeCloseTo(expected.height, 1);
}

function expectHaloInsideSlot(sample: PulseSample): void {
  const haloRight = sample.halo.x + sample.halo.width;
  const haloBottom = sample.halo.y + sample.halo.height;
  const slotRight = sample.slot.x + sample.slot.width;
  const slotBottom = sample.slot.y + sample.slot.height;
  expect(sample.halo.x).toBeGreaterThanOrEqual(sample.slot.x - 0.1);
  expect(sample.halo.y).toBeGreaterThanOrEqual(sample.slot.y - 0.1);
  expect(haloRight).toBeLessThanOrEqual(slotRight + 0.1);
  expect(haloBottom).toBeLessThanOrEqual(slotBottom + 0.1);
  expect(sample.halo.x + sample.halo.width / 2).toBeCloseTo(
    sample.slot.x + sample.slot.width / 2,
    1,
  );
  expect(sample.halo.y + sample.halo.height / 2).toBeCloseTo(
    sample.slot.y + sample.slot.height / 2,
    1,
  );
}

/**
 * Seeks the running count halo through one pulse by browser animation time,
 * verifies the visible growth/recession and stable heading geometry, then
 * restores the animation.
 */
export async function expectRunningCountPulse(badge: Locator): Promise<void> {
  const observation = await badge.evaluate((root): PulseObservation => {
    const readBox = (element: Element): Box => {
      const rect = element.getBoundingClientRect();
      return { x: rect.x, y: rect.y, width: rect.width, height: rect.height };
    };
    const halo = root.querySelector<HTMLElement>('[data-testid$="-halo"]');
    const dot = root.querySelector<HTMLElement>('[data-testid$="-dot"]');
    const count = root.lastElementChild as HTMLElement | null;
    const control = root.closest("button");
    const header = control?.parentElement ?? null;
    const slot = halo?.parentElement ?? null;
    if (!halo || !dot || !count || !control || !header || !slot) {
      throw new Error("Running count heading badge is missing its pulse elements");
    }
    const animation = halo.getAnimations()[0];
    if (!(animation instanceof CSSAnimation)) {
      throw new Error("Running count halo has no CSS animation");
    }
    const timing = animation.effect!.getComputedTiming();
    const duration = Number(timing.duration);
    const name = animation.animationName;
    const timingFunction = getComputedStyle(halo).animationTimingFunction;
    const sampleAt = (time: number): PulseSample => {
      animation.currentTime = time;
      return {
        halo: readBox(halo),
        haloOpacity: Number.parseFloat(getComputedStyle(halo).opacity),
        slot: readBox(slot),
        dot: readBox(dot),
        badge: readBox(root),
        count: readBox(count),
        control: readBox(control),
        header: readBox(header),
      };
    };
    animation.pause();
    const start = sampleAt(0);
    const peak = sampleAt(duration / 2);
    const returned = sampleAt(duration * 0.9);
    animation.currentTime = 0;
    animation.play();
    return {
      animation: {
        name,
        duration,
        iterations: String(timing.iterations),
        timingFunction,
      },
      start,
      peak,
      returned,
    };
  });

  expect(observation.animation).toEqual({
    name: "workspace-running-task-count-halo",
    duration: RUNNING_COUNT_PULSE_DURATION_MS,
    iterations: "Infinity",
    timingFunction: "ease-in-out",
  });

  expect(observation.start.halo.width).toBeGreaterThanOrEqual(8.5);
  expect(observation.start.halo.width).toBeLessThanOrEqual(9.5);
  expect(observation.start.halo.height).toBeCloseTo(observation.start.halo.width, 1);
  expect(observation.start.haloOpacity).toBeCloseTo(0.2, 1);

  expect(observation.peak.halo.width).toBeGreaterThanOrEqual(13);
  expect(observation.peak.halo.width).toBeLessThanOrEqual(14);
  expect(observation.peak.halo.height).toBeCloseTo(observation.peak.halo.width, 1);
  expect(observation.peak.halo.width - observation.start.halo.width).toBeGreaterThanOrEqual(3);
  expect(observation.peak.haloOpacity).toBeGreaterThanOrEqual(0.5);

  expect(observation.returned.halo.width).toBeGreaterThanOrEqual(
    observation.start.halo.width - 0.25,
  );
  expect(observation.returned.halo.width).toBeLessThanOrEqual(observation.start.halo.width + 0.5);
  expect(
    Math.abs(observation.returned.haloOpacity - observation.start.haloOpacity),
  ).toBeLessThanOrEqual(0.05);

  for (const sample of [observation.start, observation.peak, observation.returned]) {
    expect(sample.dot.width).toBeCloseTo(6, 1);
    expect(sample.dot.height).toBeCloseTo(6, 1);
    expect(sample.slot.width).toBeCloseTo(14, 1);
    expect(sample.slot.height).toBeCloseTo(14, 1);
    expectHaloInsideSlot(sample);
  }
  for (const sample of [observation.peak, observation.returned]) {
    expectSameBox(sample.dot, observation.start.dot);
    expectSameBox(sample.slot, observation.start.slot);
    expectSameBox(sample.badge, observation.start.badge);
    expectSameBox(sample.count, observation.start.count);
    expectSameBox(sample.control, observation.start.control);
    expectSameBox(sample.header, observation.start.header);
  }

  await expect
    .poll(() =>
      badge
        .locator('[data-testid$="-halo"]')
        .evaluate((element) => element.getAnimations()[0]?.playState),
    )
    .toBe("running");
}

export async function expectStillRunningCountUnderReducedMotion(
  page: Page,
  badge: Locator,
): Promise<void> {
  await page.emulateMedia({ reducedMotion: "reduce" });
  const halo = badge.locator('[data-testid$="-halo"]');
  const dot = badge.locator('[data-testid$="-dot"]');
  await expect
    .poll(() => halo.evaluate((element) => getComputedStyle(element).animationName))
    .toBe("none");
  await expect.poll(() => halo.evaluate((element) => element.getAnimations().length)).toBe(0);
  await expect(halo).toHaveCSS("opacity", "0");
  await expect(dot).toBeVisible();
  const dotBox = await dot.boundingBox();
  expect(dotBox?.width).toBeCloseTo(6, 1);
  expect(dotBox?.height).toBeCloseTo(6, 1);
}
