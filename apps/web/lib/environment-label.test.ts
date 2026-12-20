import { describe, expect, it } from "vitest";
import { formatEnvironmentLabel } from "./environment-label";

describe("formatEnvironmentLabel", () => {
  it("joins a distinct executor profile to its executor", () => {
    expect(formatEnvironmentLabel("K8s", "Dev")).toBe("K8s · Dev");
  });

  it("does not repeat a profile name that matches the executor", () => {
    expect(formatEnvironmentLabel("K8s", "K8s")).toBe("K8s");
  });

  it("returns an empty label when neither name is available", () => {
    expect(formatEnvironmentLabel(undefined, undefined)).toBe("");
  });
});
