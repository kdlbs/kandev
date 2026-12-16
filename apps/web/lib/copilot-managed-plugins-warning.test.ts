import { describe, expect, it } from "vitest";
import { mergeCopilotManagedPluginsWarningAt } from "./copilot-managed-plugins-warning";

describe("mergeCopilotManagedPluginsWarningAt", () => {
  it("keeps the earliest RFC3339Nano value within one millisecond", () => {
    const earlier = "2026-11-30T10:00:05.000000001Z";
    const later = "2026-11-30T10:00:05.000000002Z";
    expect(mergeCopilotManagedPluginsWarningAt(later, earlier)).toBe(earlier);
    expect(mergeCopilotManagedPluginsWarningAt(earlier, later)).toBe(earlier);
  });

  it("rejects malformed incoming values and preserves a valid existing value", () => {
    const valid = "2026-11-30T10:00:05Z";
    expect(mergeCopilotManagedPluginsWarningAt(valid, "not-a-timestamp")).toBe(valid);
    expect(mergeCopilotManagedPluginsWarningAt("not-a-timestamp", valid)).toBe(valid);
  });
});
