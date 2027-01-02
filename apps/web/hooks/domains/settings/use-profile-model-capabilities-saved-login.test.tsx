import { StateProvider } from "@/components/state-provider";
import { cleanup, renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type {
  AgentModelConfigResponse,
  DynamicModelsResponse,
  ModelConfig,
  ResolveAgentModelConfigRequest,
} from "@/lib/types/http";

const probeAgentProfileMock = vi.fn();
const resolveAgentModelConfigMock = vi.fn();

vi.mock("@/lib/api/domains/settings-api", () => ({
  resolveAgentModelConfig: (...args: unknown[]) => resolveAgentModelConfigMock(...args),
}));

vi.mock("@/lib/api/domains/profile-capability-api", () => ({
  probeAgentProfile: (...args: unknown[]) => probeAgentProfileMock(...args),
}));

import {
  useProfileModelCapabilities,
  type ProfileModelSelection,
} from "./use-profile-model-capabilities";

const agentName = "opencode-acp";
const profileId = "profile-a";
const modelId = "opencode-go/test-model";
const contextRevision = "revision-a";

const modelConfig: ModelConfig = {
  default_model: modelId,
  available_models: [],
  supports_dynamic_models: true,
  status: "ok",
};

const savedLaunchSettings = {
  mode: "build",
  env_vars: [{ key: "OPENCODE_API_KEY", value: "profile-key" }],
  cli_flags: [],
  command_prefix: "",
};

const initialProfile: ProfileModelSelection = {
  model: modelId,
  mode: "build",
  env_vars: savedLaunchSettings.env_vars,
  cli_flags: savedLaunchSettings.cli_flags,
  command_prefix: savedLaunchSettings.command_prefix,
};

function stateProviderWrapper({ children }: { children: ReactNode }) {
  return <StateProvider>{children}</StateProvider>;
}

function capabilityResponse(): DynamicModelsResponse {
  return {
    agent_name: agentName,
    status: "ok",
    models: [{ id: modelId, name: "OpenCode Go test model" }],
    current_model_id: modelId,
    modes: [{ id: "build", name: "Build" }],
    current_mode_id: "build",
    commands: [],
    context_revision: contextRevision,
    overridden_env_key: "OPENCODE_API_KEY",
    error: null,
  };
}

function optionResponse(request: ResolveAgentModelConfigRequest): AgentModelConfigResponse {
  return {
    agent_name: agentName,
    model: request.model,
    status: "ok",
    config_options: [],
    context_revision: contextRevision,
    error: null,
  };
}

afterEach(() => {
  cleanup();
  probeAgentProfileMock.mockReset();
  resolveAgentModelConfigMock.mockReset();
});

describe("saved OpenCode login capability", () => {
  it("only exposes the warning field for the current launch settings", async () => {
    probeAgentProfileMock.mockResolvedValueOnce(capabilityResponse());
    resolveAgentModelConfigMock.mockImplementation(
      async (_agent: string, request: ResolveAgentModelConfigRequest) => optionResponse(request),
    );

    const { result, rerender } = renderHook(
      ({ profile }) =>
        useProfileModelCapabilities(agentName, profile, modelConfig, vi.fn(), {
          profileId,
          savedLaunchSettings,
        }),
      { initialProps: { profile: initialProfile }, wrapper: stateProviderWrapper },
    );

    await waitFor(() => expect(result.current.discoveryState).toBe("ready"));
    expect(result.current.overriddenEnvKey).toBe("OPENCODE_API_KEY");

    rerender({
      profile: {
        ...initialProfile,
        env_vars: [{ key: "OPENCODE_API_KEY", value: "edited-key" }],
      },
    });

    expect(result.current.discoveryState).toBe("stale");
    expect(result.current.overriddenEnvKey).toBeUndefined();
  });
});
