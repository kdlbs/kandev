import { describe, expect, it } from "vitest";
import { maxTaskMemoryCustomGiB, TASK_MEMORY_GIB } from "./use-task-memory-settings";

describe("maxTaskMemoryCustomGiB", () => {
  it("returns the whole number of GiB that usable memory holds", () => {
    expect(maxTaskMemoryCustomGiB(22 * TASK_MEMORY_GIB)).toBe(22);
    expect(maxTaskMemoryCustomGiB(22.9 * TASK_MEMORY_GIB)).toBe(22);
  });

  it("returns zero below one GiB so no custom size passes the backend bound", () => {
    expect(maxTaskMemoryCustomGiB(0)).toBe(0);
    expect(maxTaskMemoryCustomGiB(TASK_MEMORY_GIB - 1)).toBe(0);
  });
});
