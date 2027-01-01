import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type {
  AgentModelConfigResponse,
  DynamicModelsResponse,
  ModelConfig,
  ProfileEnvVar,
  ResolveAgentModelConfigRequest,
} from "@/lib/types/http";

const AGENT = "cache-agent";
const PROFILE_ID = "cache-profile";
const REVISION = "cache-revision";
const MODEL_A = "model-a";
const MODEL_B = "model-b";
const EFFORT = "effort";
const probeAgentProfileMock = vi.fn();
const resolveAgentModelConfigMock = vi.fn();

vi.mock("@/lib/api/domains/settings-api", () => ({
  resolveAgentModelConfig: (...args: unknown[]) => resolveAgentModelConfigMock(...args),
}));

vi.mock("@/lib/api/domains/profile-capability-api", () => ({
  probeAgentProfile: (...args: unknown[]) => probeAgentProfileMock(...args),
}));

import { useProfileModelCapabilities } from "./use-profile-model-capabilities";

const modelConfig: ModelConfig = {
  default_model: MODEL_A,
  available_models: [],
  supports_dynamic_models: true,
  status: "ok",
};

const savedLaunchSettings = {
  mode: "",
  env_vars: [],
  cli_flags: [],
  command_prefix: "",
};

const initialProfile = {
  model: MODEL_A,
  mode: "",
  env_vars: [] as ProfileEnvVar[],
  cli_flags: [],
  command_prefix: "",
  config_options: {} as Record<string, string>,
};

afterEach(() => {
  cleanup();
  probeAgentProfileMock.mockReset();
  resolveAgentModelConfigMock.mockReset();
});

function capabilityResponse(): DynamicModelsResponse {
  return {
    agent_name: AGENT,
    status: "ok",
    models: [
      { id: MODEL_A, name: "Model A" },
      { id: MODEL_B, name: "Model B" },
    ],
    modes: [],
    commands: [],
    current_model_id: MODEL_A,
    context_revision: REVISION,
    error: null,
  };
}

type OptionChoice = { value: string; name: string };

function optionResponse(
  model: string,
  value: "medium" | "max",
  choices: OptionChoice[] = [
    { value: "medium", name: "Medium" },
    { value: "max", name: "Max" },
  ],
): AgentModelConfigResponse {
  return {
    agent_name: AGENT,
    model,
    status: "ok",
    config_options: [
      {
        type: "select",
        id: EFFORT,
        name: "Effort",
        current_value: value,
        options: choices,
      },
    ],
    context_revision: REVISION,
    error: null,
  };
}

type ProfileHookProps = { currentProfile: typeof initialProfile; profileId?: string };

function renderProfile(profile: typeof initialProfile, profileId = PROFILE_ID, onChange = vi.fn()) {
  return renderHook<ReturnType<typeof useProfileModelCapabilities>, ProfileHookProps>(
    (props) =>
      useProfileModelCapabilities(AGENT, props.currentProfile, modelConfig, onChange, {
        profileId: props.profileId ?? profileId,
        savedLaunchSettings,
      }),
    { initialProps: { currentProfile: profile } },
  );
}

describe("useProfileModelCapabilities option cache", () => {
  it("keeps resolved options without re-probing when option values change", async () => {
    probeAgentProfileMock.mockResolvedValueOnce(capabilityResponse());
    resolveAgentModelConfigMock.mockImplementation(
      async (_agent: string, request: ResolveAgentModelConfigRequest) =>
        optionResponse(request.model, "medium"),
    );
    const profile = { ...initialProfile, config_options: { [EFFORT]: "medium" } };
    const { result, rerender } = renderProfile(profile);

    await waitFor(() => expect(result.current.configStatus).toBe("ok"));
    expect(resolveAgentModelConfigMock).toHaveBeenCalledTimes(1);
    expect(resolveAgentModelConfigMock).toHaveBeenCalledWith(AGENT, {
      model: MODEL_A,
      profile_id: PROFILE_ID,
    });
    expect(result.current.configOptions).toHaveLength(1);

    rerender({ currentProfile: { ...profile, config_options: { [EFFORT]: "max" } } });

    expect(resolveAgentModelConfigMock).toHaveBeenCalledTimes(1);
    expect(result.current.configIsLoading).toBe(false);
    expect(result.current.configOptions).toHaveLength(1);
  });

  it("reuses cached options for a revisited model until explicit refresh", async () => {
    probeAgentProfileMock.mockResolvedValueOnce(capabilityResponse());
    resolveAgentModelConfigMock.mockImplementation(
      async (_agent: string, request: ResolveAgentModelConfigRequest) =>
        optionResponse(request.model, request.model === MODEL_B ? "max" : "medium"),
    );
    const { result, rerender } = renderProfile(initialProfile);

    await waitFor(() => expect(result.current.configStatus).toBe("ok"));
    expect(resolveAgentModelConfigMock).toHaveBeenCalledTimes(1);

    rerender({ currentProfile: { ...initialProfile, model: MODEL_B } });
    await waitFor(() => expect(resolveAgentModelConfigMock).toHaveBeenCalledTimes(2));
    await waitFor(() => expect(result.current.configStatus).toBe("ok"));

    rerender({ currentProfile: initialProfile });
    expect(result.current.configIsLoading).toBe(false);
    expect(result.current.configStatus).toBe("ok");
    expect(result.current.configOptions[0]?.current_value).toBe("medium");
    expect(resolveAgentModelConfigMock).toHaveBeenCalledTimes(2);

    await act(async () => {
      await result.current.refreshModelConfig();
    });
    expect(resolveAgentModelConfigMock).toHaveBeenCalledTimes(3);
  });

  it("reconciles an invalid saved option after a model switch without another probe", async () => {
    const onChange = vi.fn();
    probeAgentProfileMock.mockResolvedValueOnce(capabilityResponse());
    resolveAgentModelConfigMock.mockImplementation(
      async (_agent: string, request: ResolveAgentModelConfigRequest) =>
        request.model === MODEL_B
          ? optionResponse(MODEL_B, "max", [{ value: "max", name: "Max" }])
          : optionResponse(MODEL_A, "medium"),
    );
    const profile = { ...initialProfile, config_options: { [EFFORT]: "medium" } };
    const { result, rerender } = renderProfile(profile, PROFILE_ID, onChange);

    await waitFor(() => expect(result.current.configStatus).toBe("ok"));
    expect(resolveAgentModelConfigMock).toHaveBeenCalledTimes(1);
    expect(onChange).not.toHaveBeenCalled();

    rerender({ currentProfile: { ...profile, model: MODEL_B } });

    await waitFor(() => expect(onChange).toHaveBeenCalledWith({ config_options: {} }));
    await waitFor(() => expect(result.current.configStatus).toBe("ok"));
    expect(resolveAgentModelConfigMock).toHaveBeenCalledTimes(2);
  });
});

describe("useProfileModelCapabilities option cache invalidation", () => {
  it("invalidates cached options when the profile identity changes", async () => {
    probeAgentProfileMock.mockResolvedValue(capabilityResponse());
    resolveAgentModelConfigMock.mockImplementation(
      async (_agent: string, request: ResolveAgentModelConfigRequest) =>
        optionResponse(request.model, request.model === MODEL_B ? "max" : "medium"),
    );
    const { result, rerender } = renderProfile(initialProfile);

    await waitFor(() => expect(result.current.configStatus).toBe("ok"));
    expect(resolveAgentModelConfigMock).toHaveBeenCalledTimes(1);

    rerender({ currentProfile: { ...initialProfile, model: MODEL_B } });
    await waitFor(() => expect(resolveAgentModelConfigMock).toHaveBeenCalledTimes(2));
    rerender({ currentProfile: initialProfile });
    expect(resolveAgentModelConfigMock).toHaveBeenCalledTimes(2);

    rerender({ currentProfile: initialProfile, profileId: "other-cache-profile" });
    await waitFor(() => expect(resolveAgentModelConfigMock).toHaveBeenCalledTimes(3));
  });

  it("invalidates cached options when launch settings change", async () => {
    probeAgentProfileMock.mockResolvedValue(capabilityResponse());
    resolveAgentModelConfigMock.mockImplementation(
      async (_agent: string, request: ResolveAgentModelConfigRequest) =>
        optionResponse(request.model, request.model === MODEL_B ? "max" : "medium"),
    );
    const { result, rerender } = renderProfile(initialProfile);

    await waitFor(() => expect(result.current.configStatus).toBe("ok"));
    expect(resolveAgentModelConfigMock).toHaveBeenCalledTimes(1);

    rerender({ currentProfile: { ...initialProfile, model: MODEL_B } });
    await waitFor(() => expect(resolveAgentModelConfigMock).toHaveBeenCalledTimes(2));
    rerender({ currentProfile: initialProfile });
    expect(resolveAgentModelConfigMock).toHaveBeenCalledTimes(2);

    rerender({
      currentProfile: {
        ...initialProfile,
        env_vars: [{ key: "PROFILE", value: "draft" }],
      },
    });
    await act(async () => {
      await result.current.refresh();
    });
    await waitFor(() => expect(resolveAgentModelConfigMock).toHaveBeenCalledTimes(3));
  });
});
