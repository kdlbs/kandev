import { describe, expect, it } from "vitest";
import { executorProfileSummary } from "./executor-profile-summary";

const t = (key: string) => key.replace("executors:", "");

describe("executorProfileSummary", () => {
  it.each([
    ["local", {}, "profileSummaryLocal"],
    ["sprites", {}, "Label, spriteVersion1"],
    ["sprites", { sprites_version: "2" }, "Label, spriteVersion2"],
    ["sprites", { sprites_version: "2", sprites_max_ram_gb: "24" }, "Label, spriteVersion2, 24 GB"],
    ["mock_remote", {}, "Label"],
  ])("summarises a %s profile", (type, config, expected) => {
    expect(executorProfileSummary(type, { config }, "Label", t)).toBe(expected);
  });
});
