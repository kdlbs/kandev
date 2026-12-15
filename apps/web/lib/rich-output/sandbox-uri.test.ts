import { describe, expect, it } from "vitest";
import { canonicalSandboxSegment, defaultSandboxUri, isCanonicalSandboxUri } from "./sandbox-uri";

describe("canonical sandbox names", () => {
  it("derives the full workspace-relative path alias", () => {
    expect(defaultSandboxUri(".kandev/ux3656/repos-v2.png")).toBe(
      "sandbox:/mnt/data/.kandev/ux3656/repos-v2.png",
    );
    expect(defaultSandboxUri("./reports/chart one.png")).toBe(
      "sandbox:/mnt/data/reports/chart%20one.png",
    );
    expect(defaultSandboxUri("reports/图.png")).toBe(
      `sandbox:/mnt/data/reports/${canonicalSandboxSegment("图")}.png`,
    );
  });

  it.each([
    "sandbox:/mnt/data/report.png",
    "sandbox:/mnt/data/reports/chart%20one.png",
    "sandbox:/mnt/data/reports/%E5%9B%BE.png",
    "sandbox:/mnt/data/.kandev/ux3656/repos-v2.png",
  ])("accepts canonical name %s", (value) => {
    expect(isCanonicalSandboxUri(value)).toBe(true);
  });

  it.each([
    "sandbox:/mnt/data/",
    "sandbox:/mnt/data/../report.png",
    "sandbox:/mnt/data/reports/..",
    "sandbox:/mnt/data/reports/./report.png",
    "sandbox:/mnt/data//report.png",
    "sandbox:/mnt/data/reports/",
    "sandbox:/mnt/data/reports\\report.png",
    "sandbox:/mnt/data/reports/report%5Cname.png",
    "sandbox:/mnt/data/reports/report%2Fname.png",
    "sandbox:/mnt/data/reports/report%2fname.png",
    "sandbox:/mnt/data/reports/report%2520name.png",
    "sandbox:/mnt/data/reports/report%2.png",
    "sandbox:/mnt/data/reports/report%C0%AF.png",
    "sandbox:/mnt/data/reports/report%00.png",
    "sandbox:/mnt/data/reports/report.png?download=1",
    "sandbox:/mnt/data/reports/report.png#section",
    "SANDBOX:/mnt/data/report.png",
    "sandbox:/mnt/other/report.png",
    `sandbox:/mnt/data/${"a".repeat(4097)}`,
  ])("rejects non-canonical name %s", (value) => {
    expect(isCanonicalSandboxUri(value)).toBe(false);
  });
});
