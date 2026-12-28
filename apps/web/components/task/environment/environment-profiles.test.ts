import { describe, expect, it } from "vitest";
import { normalizeAgentProfiles } from "@/lib/api/domains/agent-profile-normalize";
import type { Agent } from "@/lib/types/http-agents";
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
        value: [{ name: "claude-code", profiles: [{ id: "ap-1", name: "Default", envVars: [] }] }],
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

  it("reads agent profile env vars from the normalized settings response", () => {
    const agent = normalizeAgentProfiles({
      id: "agent-1",
      name: "claude-acp",
      supports_mcp: true,
      profiles: [{ id: "ap-2", name: "Default", env_vars: [{ key: "AGENT_FLAG", value: "1" }] }],
    } as unknown as Agent);
    const source = findAgentProfileSource({ status: "fulfilled", value: [agent] }, "ap-2");
    expect(source).toMatchObject({ status: "ready", envVars: [{ key: "AGENT_FLAG", value: "1" }] });
  });
});

// @covers AC-WORKSPACES-TASK-ENV-MANAGER-008.1
describe("dynamic agent profile source", () => {
  const agents = {
    status: "fulfilled" as const,
    value: [
      { name: "dynamic", profiles: [{ id: "routing", name: "Auto", envVars: [] }] },
      {
        name: "claude-acp",
        profiles: [{ id: "selected", name: "Selected", envVars: [{ key: "LOG_LEVEL" }] }],
      },
    ],
  };

  it("shows the profile a dynamic profile selected", () => {
    expect(findAgentProfileSource(agents, "routing", "selected")).toMatchObject({
      status: "ready",
      id: "selected",
      envVars: [{ key: "LOG_LEVEL" }],
    });
  });

  it("shows no agent profile before a selection", () => {
    expect(findAgentProfileSource(agents, "routing", undefined)).toEqual({ status: "none" });
  });

  it("keeps a fixed profile despite another execution profile", () => {
    expect(findAgentProfileSource(agents, "selected", "routing")).toMatchObject({
      id: "selected",
    });
  });
});
