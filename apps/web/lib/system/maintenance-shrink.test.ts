import { describe, expect, it } from "vitest";
import { shrinkLimitsMet } from "./maintenance-shrink";

const GIB = 1024 ** 3;

describe("shrinkLimitsMet", () => {
  // @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-002.1
  it("needs at least 1 GiB of unused space and a quarter of the file", () => {
    expect(shrinkLimitsMet(20 * GIB, 5 * GIB)).toBe(true);
    expect(shrinkLimitsMet(20 * GIB, 4 * GIB)).toBe(false);
    expect(shrinkLimitsMet(2 * GIB, GIB - 1)).toBe(false);
  });

  // @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-002.1
  it("never passes when a size is unknown or the file is empty", () => {
    expect(shrinkLimitsMet(undefined, 5 * GIB)).toBe(false);
    expect(shrinkLimitsMet(20 * GIB, null)).toBe(false);
    expect(shrinkLimitsMet(0, 0)).toBe(false);
  });
});
