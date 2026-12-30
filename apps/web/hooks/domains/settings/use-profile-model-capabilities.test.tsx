import { useProfileFormCapabilities } from "@/components/settings/profile-capability-helpers";
import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type {
  AgentModelConfigResponse,
  DynamicModelsResponse,
  ModelConfig,
  ProfileCapabilityRequest,
  ResolveAgentModelConfigRequest,
} from "@/lib/types/http";
import type { AgentUpdateJob } from "@/lib/api";

const MOCK_AGENT_NAME = "mock-agent";
const PROFILE_ID_A = "profile-a";
const REVISION_A = "revision-a";
const REVISION_B = "revision-b";
const DRAFT_A = "draft-a";
const DRAFT_B = "draft-b";
const SAVED_MODEL_ID = "saved-model";
const SAVED_MODEL_NAME = "Saved model";
const CATALOG_SELECTOR_DESCRIPTION = "catalog selector";
const DRAFT_B_MODEL_ID = "draft-b-model";
const DRAFT_B_MODEL_NAME = "Draft B model";
const probeAgentProfileMock = vi.fn();
const refreshAgentProfileCatalogMock = vi.fn();
const resolveAgentModelConfigMock = vi.fn();

vi.mock("@/lib/api/domains/settings-api", () => ({
  resolveAgentModelConfig: (...args: unknown[]) => resolveAgentModelConfigMock(...args),
}));

vi.mock("@/lib/api/domains/profile-capability-api", () => ({
  probeAgentProfile: (...args: unknown[]) => probeAgentProfileMock(...args),
  refreshAgentProfileCatalog: (...args: unknown[]) => refreshAgentProfileCatalogMock(...args),
}));

import { useProfileModelCapabilities } from "./use-profile-model-capabilities";
import { StateProvider, useAppStoreApi } from "@/components/state-provider";

let profileStore: ReturnType<typeof useAppStoreApi> | null = null;

function StoreCapture() {
  profileStore = useAppStoreApi();
  return null;
}

function profileStoreWrapper({ children }: { children: ReactNode }) {
  return (
    <StateProvider>
      <StoreCapture />
      {children}
    </StateProvider>
  );
}

function updateJob(overrides: Partial<AgentUpdateJob> = {}): AgentUpdateJob {
  return {
    job_id: "activation-1",
    agent_name: MOCK_AGENT_NAME,
    status: "succeeded",
    started_at: "2026-01-01T00:00:00.000Z",
    finished_at: "2026-01-01T00:01:00.000Z",
    ...overrides,
  };
}

const modelConfig: ModelConfig = {
  default_model: SAVED_MODEL_ID,
  available_models: [],
  supports_dynamic_models: true,
  status: "ok",
};

function capabilityResponse(
  models: { id: string; name: string }[],
  contextRevision: string,
  observedVersion?: string,
): DynamicModelsResponse {
  return {
    agent_name: MOCK_AGENT_NAME,
    status: "ok",
    models,
    modes: [{ id: "default", name: "Default" }],
    commands: [],
    current_model_id: models[0]?.id,
    current_mode_id: "default",
    context_revision: contextRevision,
    ...(observedVersion
      ? {
          runtime_info: {
            scope: "host",
            observed_at: "2026-01-01T00:00:00.000Z",
            components: [
              {
                role: "bridge",
                name: "ACP bridge",
                source: "managed",
                owner: "kandev",
                effective_version: "1.1.0",
                observed_version: observedVersion,
              },
            ],
          },
        }
      : {}),
    error: null,
  };
}

function policyBlockedCapabilityResponse(contextRevision: string): DynamicModelsResponse {
  return {
    ...capabilityResponse([], contextRevision),
    status: "unsupported",
    reason_code: "policy_unverified",
    error: "profile launch settings are unsupported by this agent",
  };
}

function optionResponse(model: string, contextRevision: string): AgentModelConfigResponse {
  return {
    agent_name: MOCK_AGENT_NAME,
    model,
    status: "ok",
    config_options: [],
    context_revision: contextRevision,
    error: null,
  };
}

const savedLaunchSettings = {
  mode: "",
  env_vars: [{ key: "MOCK_AGENT_PROFILE_CATALOG", value: "saved" }],
  cli_flags: [],
  command_prefix: "",
};

const initialProfile = {
  model: SAVED_MODEL_ID,
  mode: "",
  env_vars: savedLaunchSettings.env_vars,
  cli_flags: savedLaunchSettings.cli_flags,
  command_prefix: savedLaunchSettings.command_prefix,
};

afterEach(() => {
  cleanup();
  profileStore = null;
  probeAgentProfileMock.mockReset();
  refreshAgentProfileCatalogMock.mockReset();
  resolveAgentModelConfigMock.mockReset();
});

describe("useProfileModelCapabilities", () => {
  it("discovers a saved profile and resolves options in the same profile context", async () => {
    probeAgentProfileMock.mockResolvedValueOnce(
      capabilityResponse([{ id: SAVED_MODEL_ID, name: SAVED_MODEL_NAME }], REVISION_A),
    );
    resolveAgentModelConfigMock.mockImplementation(
      async (_agent: string, request: ResolveAgentModelConfigRequest) =>
        optionResponse(request.model, REVISION_A),
    );

    const { result } = renderHook(() =>
      useProfileModelCapabilities(MOCK_AGENT_NAME, initialProfile, modelConfig, vi.fn(), {
        profileId: PROFILE_ID_A,
        savedLaunchSettings,
      }),
    );

    await waitFor(() => expect(result.current.discoveryState).toBe("ready"));
    await waitFor(() => expect(resolveAgentModelConfigMock).toHaveBeenCalledTimes(1));
    expect(probeAgentProfileMock).toHaveBeenCalledWith(MOCK_AGENT_NAME, {
      profile_id: PROFILE_ID_A,
    });
    expect(resolveAgentModelConfigMock).toHaveBeenCalledWith(MOCK_AGENT_NAME, {
      model: SAVED_MODEL_ID,
      profile_id: PROFILE_ID_A,
    });
    expect(result.current.capabilities.models).toEqual([
      { id: SAVED_MODEL_ID, name: SAVED_MODEL_NAME },
    ]);
    expect(result.current.configStatus).toBe("ok");
  });

  it("does not repeat option discovery when equivalent config values are recreated", async () => {
    probeAgentProfileMock.mockResolvedValueOnce(
      capabilityResponse([{ id: SAVED_MODEL_ID, name: SAVED_MODEL_NAME }], REVISION_A),
    );
    resolveAgentModelConfigMock.mockImplementation(
      async (_agent: string, request: ResolveAgentModelConfigRequest) =>
        optionResponse(request.model, REVISION_A),
    );

    const profile = { ...initialProfile, config_options: { effort: "medium" } };
    const { result, rerender } = renderHook(
      ({ currentProfile }) =>
        useProfileModelCapabilities(MOCK_AGENT_NAME, currentProfile, modelConfig, vi.fn(), {
          profileId: PROFILE_ID_A,
          savedLaunchSettings,
        }),
      { initialProps: { currentProfile: profile } },
    );

    await waitFor(() => expect(result.current.configStatus).toBe("ok"));
    expect(resolveAgentModelConfigMock).toHaveBeenCalledTimes(1);

    rerender({ currentProfile: { ...profile, config_options: { effort: "medium" } } });

    expect(resolveAgentModelConfigMock).toHaveBeenCalledTimes(1);
  });

  it("keeps failed model-option discovery retryable in the same profile context", async () => {
    probeAgentProfileMock.mockResolvedValueOnce(
      capabilityResponse([{ id: SAVED_MODEL_ID, name: SAVED_MODEL_NAME }], REVISION_A),
    );
    resolveAgentModelConfigMock
      .mockRejectedValueOnce(new Error("temporary probe failure"))
      .mockResolvedValueOnce(optionResponse(SAVED_MODEL_ID, REVISION_A));

    const { result } = renderHook(() =>
      useProfileModelCapabilities(MOCK_AGENT_NAME, initialProfile, modelConfig, vi.fn(), {
        profileId: PROFILE_ID_A,
        savedLaunchSettings,
      }),
    );

    await waitFor(() => expect(result.current.configStatus).toBe("failed"));
    expect(result.current.configIsLoading).toBe(false);
    expect(result.current.configError).toBe("temporary probe failure");

    await act(async () => {
      await result.current.refreshModelConfig();
    });

    expect(resolveAgentModelConfigMock).toHaveBeenCalledTimes(2);
    expect(result.current.configStatus).toBe("ok");
    expect(result.current.configIsLoading).toBe(false);
  });
});

describe("useProfileModelCapabilities policy feedback", () => {
  it("keeps policy-blocked capability metadata without changing the saved model or options", async () => {
    const selectedPluginIds = ["installed:m/spark"];
    const profile = {
      ...initialProfile,
      config_options: { effort: "high", reasoning: "balanced" },
      copilot_selected_plugins: selectedPluginIds,
    };
    const launchSettings = {
      ...savedLaunchSettings,
      copilot_selected_plugins: selectedPluginIds,
    };
    const onChange = vi.fn();
    probeAgentProfileMock.mockResolvedValueOnce(policyBlockedCapabilityResponse(REVISION_A));

    const { result } = renderHook(() =>
      useProfileModelCapabilities(MOCK_AGENT_NAME, profile, modelConfig, onChange, {
        profileId: PROFILE_ID_A,
        savedLaunchSettings: launchSettings,
      }),
    );

    await waitFor(() => expect(result.current.discoveryState).toBe("failed"));
    expect(result.current.capabilities.status).toBe("unsupported");
    expect(result.current.capabilities.reasonCode).toBe("policy_unverified");
    expect(result.current.capabilities.models).toEqual([]);
    expect(profile.model).toBe(SAVED_MODEL_ID);
    expect(profile.config_options).toEqual({ effort: "high", reasoning: "balanced" });
    expect(resolveAgentModelConfigMock).not.toHaveBeenCalled();
    expect(onChange).not.toHaveBeenCalled();
  });

  it("retains a model-option policy reason without reconciling saved values", async () => {
    const selectedPluginIds = ["installed:m/spark"];
    const profile = {
      ...initialProfile,
      config_options: { effort: "high", reasoning: "balanced" },
      copilot_selected_plugins: selectedPluginIds,
    };
    const launchSettings = {
      ...savedLaunchSettings,
      copilot_selected_plugins: selectedPluginIds,
    };
    const onChange = vi.fn();
    probeAgentProfileMock.mockResolvedValueOnce(
      capabilityResponse([{ id: SAVED_MODEL_ID, name: SAVED_MODEL_NAME }], REVISION_A),
    );
    resolveAgentModelConfigMock.mockResolvedValueOnce({
      ...optionResponse(SAVED_MODEL_ID, REVISION_A),
      status: "unsupported",
      reason_code: "policy_unverified",
      error: "model option resolution failed",
    });

    const { result } = renderHook(() =>
      useProfileModelCapabilities(MOCK_AGENT_NAME, profile, modelConfig, onChange, {
        profileId: PROFILE_ID_A,
        savedLaunchSettings: launchSettings,
      }),
    );

    await waitFor(() => expect(result.current.configStatus).toBe("unsupported"));
    expect(result.current.configReasonCode).toBe("policy_unverified");
    expect(result.current.configError).toBe("model option resolution failed");
    expect(profile.model).toBe(SAVED_MODEL_ID);
    expect(profile.config_options).toEqual({ effort: "high", reasoning: "balanced" });
    expect(onChange).not.toHaveBeenCalled();
  });
});

describe("useProfileModelCapabilities response ordering", () => {
  it("rejects a delayed blocked-profile failure after an empty-selection recovery succeeds", async () => {
    const selectedPluginIds = ["installed:m/spark"];
    const selectedProfile = { ...initialProfile, copilot_selected_plugins: selectedPluginIds };
    const selectedLaunchSettings = {
      ...savedLaunchSettings,
      copilot_selected_plugins: selectedPluginIds,
    };
    probeAgentProfileMock.mockResolvedValueOnce(policyBlockedCapabilityResponse(REVISION_A));
    const onChange = vi.fn();
    const { result, rerender } = renderHook(
      ({ profile }) =>
        useProfileModelCapabilities(MOCK_AGENT_NAME, profile, modelConfig, onChange, {
          profileId: PROFILE_ID_A,
          savedLaunchSettings: selectedLaunchSettings,
        }),
      { initialProps: { profile: selectedProfile } },
    );

    await waitFor(() => expect(result.current.capabilities.reasonCode).toBe("policy_unverified"));
    let rejectOldProbe: ((error: Error) => void) | undefined;
    refreshAgentProfileCatalogMock.mockImplementationOnce(
      () =>
        new Promise<DynamicModelsResponse>((_resolve, reject) => {
          rejectOldProbe = reject;
        }),
    );
    let oldRefresh: Promise<void> | undefined;
    act(() => {
      oldRefresh = result.current.refresh();
    });
    await waitFor(() => expect(refreshAgentProfileCatalogMock).toHaveBeenCalledOnce());

    const recoveredProfile = { ...selectedProfile, copilot_selected_plugins: [] };
    rerender({ profile: recoveredProfile });
    probeAgentProfileMock.mockResolvedValueOnce(
      capabilityResponse([{ id: "recovered-model", name: "Recovered model" }], REVISION_B),
    );
    resolveAgentModelConfigMock.mockResolvedValueOnce(
      optionResponse("recovered-model", REVISION_B),
    );
    await act(async () => {
      await result.current.refresh();
    });
    await waitFor(() => expect(result.current.discoveryState).toBe("ready"));
    await waitFor(() => expect(result.current.configStatus).toBe("ok"));

    await act(async () => {
      rejectOldProbe?.(new Error("late old profile failure"));
      await oldRefresh;
    });

    expect(result.current.discoveryState).toBe("ready");
    expect(result.current.capabilities.models).toEqual([
      { id: "recovered-model", name: "Recovered model" },
    ]);
    expect(result.current.capabilities.reasonCode).toBeUndefined();
    expect(result.current.capabilities.error).toBeNull();
    expect(onChange).not.toHaveBeenCalled();
  });
});

describe("profile discovery after runtime activation", () => {
  it("refreshes the current draft once after a matching successful update", async () => {
    probeAgentProfileMock
      .mockResolvedValueOnce(
        capabilityResponse([{ id: SAVED_MODEL_ID, name: SAVED_MODEL_NAME }], REVISION_A, "1.0.0"),
      )
      .mockResolvedValueOnce(
        capabilityResponse([{ id: "new-model", name: "New model" }], REVISION_B, "2.0.0"),
      );

    const onChange = vi.fn();
    const { result, rerender } = renderHook(
      ({ profile }) =>
        useProfileModelCapabilities(MOCK_AGENT_NAME, profile, modelConfig, onChange, {
          profileId: PROFILE_ID_A,
          savedLaunchSettings,
        }),
      { initialProps: { profile: initialProfile }, wrapper: profileStoreWrapper },
    );

    await waitFor(() => expect(result.current.discoveryState).toBe("ready"));
    expect(probeAgentProfileMock).toHaveBeenCalledTimes(1);

    const draft = {
      ...initialProfile,
      env_vars: [{ key: "MOCK_AGENT_PROFILE_CATALOG", value: "activated-draft" }],
      command_prefix: "mock-agent --activated-profile",
    };
    rerender({ profile: draft });
    expect(result.current.discoveryState).toBe("stale");

    await act(async () => {
      profileStore!.getState().upsertAgentUpdateJob(updateJob());
    });

    await waitFor(() => expect(probeAgentProfileMock).toHaveBeenCalledTimes(2));
    expect(probeAgentProfileMock).toHaveBeenLastCalledWith(MOCK_AGENT_NAME, {
      profile_id: PROFILE_ID_A,
      launch_settings: {
        mode: "",
        env_vars: [
          {
            key: "MOCK_AGENT_PROFILE_CATALOG",
            value: "activated-draft",
            secret_id: undefined,
          },
        ],
        cli_flags: [],
        command_prefix: "mock-agent --activated-profile",
      },
      refresh: true,
    });
    expect(result.current.capabilities.models).toEqual([{ id: "new-model", name: "New model" }]);
    expect(result.current.discoveryState).toBe("ready");
    expect(result.current.runtimeInfo?.components[0]?.observed_version).toBe("2.0.0");
    expect(draft.model).toBe(SAVED_MODEL_ID);
    expect(onChange).not.toHaveBeenCalled();

    await act(async () => {
      profileStore!.getState().upsertAgentUpdateJob(updateJob());
    });
    expect(probeAgentProfileMock).toHaveBeenCalledTimes(2);
  });
});

describe("stale profile runtime observations", () => {
  it("keeps the last runtime observation visible when the launch draft changes", async () => {
    probeAgentProfileMock.mockResolvedValueOnce(
      capabilityResponse([{ id: SAVED_MODEL_ID, name: SAVED_MODEL_NAME }], REVISION_A, "1.0.0"),
    );

    const { result, rerender } = renderHook(
      ({ profile }) =>
        useProfileModelCapabilities(MOCK_AGENT_NAME, profile, modelConfig, vi.fn(), {
          profileId: PROFILE_ID_A,
          savedLaunchSettings,
        }),
      { initialProps: { profile: initialProfile } },
    );

    await waitFor(() => expect(result.current.discoveryState).toBe("ready"));
    rerender({
      profile: {
        ...initialProfile,
        env_vars: [{ key: "MOCK_AGENT_PROFILE_CATALOG", value: "edited-draft" }],
      },
    });

    expect(result.current.discoveryState).toBe("stale");
    expect(result.current.capabilities.models).toEqual([]);
    expect(result.current.runtimeInfo?.components[0]?.observed_version).toBe("1.0.0");
  });
});

describe("runtime update job baselines", () => {
  it("ignores historical, failed, and unrelated runtime update jobs", async () => {
    const historical = updateJob({ job_id: "historical" });
    const wrapper = ({ children }: { children: ReactNode }) => (
      <StateProvider initialState={{ updateJobs: { byAgent: { [MOCK_AGENT_NAME]: historical } } }}>
        <StoreCapture />
        {children}
      </StateProvider>
    );
    probeAgentProfileMock.mockResolvedValueOnce(
      capabilityResponse([{ id: SAVED_MODEL_ID, name: SAVED_MODEL_NAME }], REVISION_A, "1.0.0"),
    );

    const { result } = renderHook(
      () =>
        useProfileModelCapabilities(MOCK_AGENT_NAME, initialProfile, modelConfig, vi.fn(), {
          profileId: PROFILE_ID_A,
          savedLaunchSettings,
        }),
      { wrapper },
    );

    await waitFor(() => expect(result.current.discoveryState).toBe("ready"));
    expect(probeAgentProfileMock).toHaveBeenCalledTimes(1);

    await act(async () => {
      profileStore!
        .getState()
        .upsertAgentUpdateJob(updateJob({ job_id: "failed", status: "failed" }));
      profileStore!
        .getState()
        .upsertAgentUpdateJob(updateJob({ job_id: "unrelated", agent_name: "other-agent" }));
    });
    expect(probeAgentProfileMock).toHaveBeenCalledTimes(1);
    expect(result.current.capabilities.models).toEqual([
      { id: SAVED_MODEL_ID, name: SAVED_MODEL_NAME },
    ]);
    expect(result.current.runtimeInfo?.components[0]?.observed_version).toBe("1.0.0");
  });
});

describe("activation refresh failure", () => {
  it("keeps the last successful snapshot when activation refresh fails", async () => {
    probeAgentProfileMock
      .mockResolvedValueOnce(
        capabilityResponse([{ id: SAVED_MODEL_ID, name: SAVED_MODEL_NAME }], REVISION_A, "1.0.0"),
      )
      .mockRejectedValueOnce(new Error("temporary profile refresh failure"));

    const { result } = renderHook(
      () =>
        useProfileModelCapabilities(MOCK_AGENT_NAME, initialProfile, modelConfig, vi.fn(), {
          profileId: PROFILE_ID_A,
          savedLaunchSettings,
        }),
      { wrapper: profileStoreWrapper },
    );

    await waitFor(() => expect(result.current.discoveryState).toBe("ready"));
    await act(async () => {
      profileStore!
        .getState()
        .upsertAgentUpdateJob(updateJob({ job_id: "activation-after-ready" }));
    });

    await waitFor(() => expect(result.current.discoveryState).toBe("failed"));
    expect(result.current.capabilities.models).toEqual([
      { id: SAVED_MODEL_ID, name: SAVED_MODEL_NAME },
    ]);
    expect(result.current.runtimeInfo?.components[0]?.observed_version).toBe("1.0.0");
  });
});

function draftProfile(catalogValue: string) {
  return {
    ...initialProfile,
    env_vars: [{ key: "MOCK_AGENT_PROFILE_CATALOG", value: catalogValue }],
    cli_flags: [{ flag: "--catalog", enabled: true, description: CATALOG_SELECTOR_DESCRIPTION }],
    command_prefix: "npx --",
  };
}

function expectedDraftLaunchSettings(catalogValue: string): ProfileCapabilityRequest {
  return {
    launch_settings: {
      mode: "",
      env_vars: [{ key: "MOCK_AGENT_PROFILE_CATALOG", value: catalogValue, secret_id: undefined }],
      cli_flags: [{ flag: "--catalog", enabled: true, description: CATALOG_SELECTOR_DESCRIPTION }],
      command_prefix: "npx --",
    },
    refresh: true,
  };
}

function renderDraftDiscovery() {
  const onChange = vi.fn();
  const draft = draftProfile(DRAFT_A);
  const hook = renderHook(
    ({ profile }) => useProfileModelCapabilities(MOCK_AGENT_NAME, profile, modelConfig, onChange),
    { initialProps: { profile: draft } },
  );
  return { ...hook, draft, onChange };
}

describe("draft profile capability discovery", () => {
  it("automatically probes the initial draft", async () => {
    probeAgentProfileMock.mockResolvedValueOnce(capabilityResponse([], REVISION_A));
    renderDraftDiscovery();
    await waitFor(() => expect(probeAgentProfileMock).toHaveBeenCalledTimes(1));
    expect(probeAgentProfileMock).toHaveBeenLastCalledWith(MOCK_AGENT_NAME, {
      launch_settings: expectedDraftLaunchSettings(DRAFT_A).launch_settings,
    });
  });

  it("rejects a stale result and resolves the new draft options", async () => {
    let resolveOldProbe: ((response: DynamicModelsResponse) => void) | undefined;
    probeAgentProfileMock.mockImplementationOnce(
      () => new Promise<DynamicModelsResponse>((resolve) => (resolveOldProbe = resolve)),
    );
    const { result, rerender, draft, onChange } = renderDraftDiscovery();

    await waitFor(() => expect(probeAgentProfileMock).toHaveBeenCalledTimes(1));

    rerender({ profile: draftProfile(DRAFT_B) });
    expect(result.current.discoveryState).toBe("stale");
    await act(async () => {
      resolveOldProbe?.(capabilityResponse([{ id: "old-model", name: "Old model" }], "old"));
    });
    expect(result.current.capabilities.models).toEqual([]);

    probeAgentProfileMock.mockResolvedValueOnce(
      capabilityResponse([{ id: DRAFT_B_MODEL_ID, name: DRAFT_B_MODEL_NAME }], REVISION_B),
    );
    resolveAgentModelConfigMock.mockImplementation(
      async (_agent: string, request: ResolveAgentModelConfigRequest) =>
        optionResponse(request.model, REVISION_B),
    );
    await act(async () => {
      await result.current.refresh();
    });

    await waitFor(() => expect(resolveAgentModelConfigMock).toHaveBeenCalledTimes(1));
    expect(probeAgentProfileMock).toHaveBeenLastCalledWith(
      MOCK_AGENT_NAME,
      expectedDraftLaunchSettings(DRAFT_B),
    );
    expect(resolveAgentModelConfigMock).toHaveBeenCalledWith(MOCK_AGENT_NAME, {
      model: SAVED_MODEL_ID,
      launch_settings: expectedDraftLaunchSettings(DRAFT_B).launch_settings,
    });
    expect(result.current.capabilities.models).toEqual([
      { id: DRAFT_B_MODEL_ID, name: DRAFT_B_MODEL_NAME },
    ]);

    rerender({
      profile: { ...draft, model: DRAFT_B_MODEL_ID, env_vars: draftProfile(DRAFT_B).env_vars },
    });
    await waitFor(() => expect(resolveAgentModelConfigMock).toHaveBeenCalledTimes(2));
    expect(resolveAgentModelConfigMock).toHaveBeenLastCalledWith(MOCK_AGENT_NAME, {
      model: DRAFT_B_MODEL_ID,
      launch_settings: expectedDraftLaunchSettings(DRAFT_B).launch_settings,
    });
    expect(onChange).not.toHaveBeenCalled();
  });
});

it("keeps automatic runtime activation on pure probing even for an unchanged saved baseline", async () => {
  probeAgentProfileMock.mockResolvedValue(
    capabilityResponse([{ id: SAVED_MODEL_ID, name: SAVED_MODEL_NAME }], REVISION_A),
  );
  const { result } = renderHook(
    () =>
      useProfileModelCapabilities(MOCK_AGENT_NAME, initialProfile, modelConfig, vi.fn(), {
        profileId: PROFILE_ID_A,
        savedLaunchSettings,
      }),
    { wrapper: profileStoreWrapper },
  );
  await waitFor(() => expect(result.current.discoveryState).toBe("ready"));
  await act(async () => {
    profileStore!.getState().upsertAgentUpdateJob(updateJob());
  });
  await waitFor(() => expect(probeAgentProfileMock).toHaveBeenCalledTimes(2));
  expect(refreshAgentProfileCatalogMock).not.toHaveBeenCalled();
});

it("migration catalog consumers do not refresh after the first launch edit", async () => {
  probeAgentProfileMock.mockResolvedValue(capabilityResponse([], REVISION_A));
  const onCatalogChange = vi.fn();
  const { result, rerender } = renderHook(
    ({ profile }) =>
      useProfileFormCapabilities(MOCK_AGENT_NAME, profile, modelConfig, vi.fn(), {
        onCatalogChange,
      }),
    { initialProps: { profile: draftProfile(DRAFT_A) } },
  );
  await waitFor(() => expect(result.current.discoveryState).toBe("ready"));
  expect(probeAgentProfileMock).toHaveBeenCalledTimes(1);
  expect(probeAgentProfileMock.mock.calls[0][1].refresh).toBeUndefined();
  rerender({ profile: draftProfile(DRAFT_B) });
  expect(result.current.discoveryState).toBe("stale");
  expect(probeAgentProfileMock).toHaveBeenCalledTimes(1);
});
