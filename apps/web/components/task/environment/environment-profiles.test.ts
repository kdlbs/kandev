import { describe, expect, it } from "vitest";
import { findAgentProfileSource, findExecutorProfileSource } from "./environment-profiles";

describe("profile sources", () => {
  it("finds the session executor profile with its env vars", () => {
    const source = findExecutorProfileSource(
      { status: "fulfilled", value: [{ id: "ep-1", name: "Docker", env_vars: [{ key: "A" }] }] },
      "ep-1",
    );
    expect(source).toEqual({
      status: "ready",
      id: "ep-1",
      name: "Docker",
      envVars: [{ key: "A" }],
      href: "/settings/executors/ep-1",
    });
  });

  it("reports none when the session has no profile and not_visible on failure", () => {
    expect(findExecutorProfileSource({ status: "fulfilled", value: [] }, undefined)).toEqual({
      status: "none",
    });
    expect(
      findExecutorProfileSource({ status: "rejected", reason: new Error("403") }, "ep-1"),
    ).toEqual({ status: "not_visible" });
    expect(findExecutorProfileSource({ status: "fulfilled", value: [] }, "ep-1")).toEqual({
      status: "not_visible",
    });
  });

  it("finds the agent profile inside its agent", () => {
    const source = findAgentProfileSource(
      {
        status: "fulfilled",
        value: [{ name: "claude-code", profiles: [{ id: "ap-1", name: "Default", env_vars: [] }] }],
      },
      "ap-1",
    );
    expect(source).toEqual({
      status: "ready",
      id: "ap-1",
      name: "Default",
      envVars: [],
      href: "/settings/agents/claude-code/profiles/ap-1",
    });
  });
});
