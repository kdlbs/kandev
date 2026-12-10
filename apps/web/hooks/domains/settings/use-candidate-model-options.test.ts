import { cleanup, renderHook } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

const resolveAgentModelConfigMock = vi.fn();
const resolveSessionModelConfigMock = vi.fn();

vi.mock("@/lib/api/domains/settings-api", () => ({
  resolveAgentModelConfig: (...args: unknown[]) => resolveAgentModelConfigMock(...args),
}));

vi.mock("@/lib/api/domains/session-api", () => ({
  resolveSessionModelConfig: (...args: unknown[]) => resolveSessionModelConfigMock(...args),
}));

import { useCandidateModelOptions } from "./use-candidate-model-options";

afterEach(() => {
  cleanup();
  resolveAgentModelConfigMock.mockReset();
  resolveSessionModelConfigMock.mockReset();
});

const optionResponse = {
  agent_name: "mock-agent",
  model: "model-b",
  status: "ok",
  config_options: [
    {
      type: "select",
      id: "effort",
      name: "Effort",
      current_value: "high",
      options: [{ value: "high", name: "High" }],
    },
  ],
  error: null,
};

describe("useCandidateModelOptions", () => {
  it("resolves profile candidates without forcing a fresh probe", async () => {
    resolveAgentModelConfigMock.mockResolvedValue(optionResponse);
    const launchSettings = {
      mode: "default",
      env_vars: [],
      cli_flags: [],
      command_prefix: "",
    };
    const { result } = renderHook(() =>
      useCandidateModelOptions({
        agentName: "mock-agent",
        profileId: "profile-a",
        mode: "default",
        launchSettings,
      }),
    );

    const options = await result.current("model-b");

    expect(resolveAgentModelConfigMock).toHaveBeenCalledWith("mock-agent", {
      model: "model-b",
      mode: "default",
      profile_id: "profile-a",
      launch_settings: launchSettings,
    });
    expect(resolveAgentModelConfigMock.mock.calls[0]?.[1]).not.toHaveProperty("refresh");
    expect(options).toEqual([
      {
        type: "select",
        id: "effort",
        name: "Effort",
        currentValue: "high",
        options: [{ value: "high", name: "High" }],
        description: undefined,
        category: undefined,
        catalog: undefined,
      },
    ]);
  });
});
