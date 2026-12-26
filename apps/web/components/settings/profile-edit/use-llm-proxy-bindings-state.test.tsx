import { parseSpriteResources } from "./sprite-resources";
import { act, renderHook } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import type { ExecutorProfile } from "@/lib/types/http";
import { useLLMProxyBindingsState } from "./use-llm-proxy-bindings-state";
import {
  LLM_PROXY_BINDINGS_CONFIG_KEY,
  serializeLLMProxyBindings,
  type LLMProxyBindingDraft,
} from "./llm-proxy-binding-draft";
import { buildSaveConfig, type ExecutorProfileConfigForm } from "./serialize-executor-config";

const bindingA: LLMProxyBindingDraft = {
  mode: "a1_static",
  credentials: [
    {
      routeId: "/openai",
      authKind: "authorization_bearer",
      source: "secret",
      secretId: "secret-a",
      handleId: "",
      workspaceId: "",
    },
  ],
};

const bindingB: LLMProxyBindingDraft = {
  ...bindingA,
  credentials: [{ ...bindingA.credentials[0], secretId: "secret-b" }],
};

const bindingC: LLMProxyBindingDraft = {
  ...bindingA,
  credentials: [{ ...bindingA.credentials[0], secretId: "secret-c" }],
};

function profile(config: Record<string, string>): ExecutorProfile {
  return { id: "profile-1", executor_id: "executor-1", name: "Profile", config } as ExecutorProfile;
}

function form(): ExecutorProfileConfigForm {
  return {
    isSprites: false,
    networkPolicyRules: [],
    spriteResources: parseSpriteResources(),
    isRemote: true,
    remoteCredentials: [],
    configBundleIds: [],
    agentEnvVars: {},
    gitIdentityMode: "override",
    localGitIdentity: { userName: "", userEmail: "" },
    gitUserName: "",
    gitUserEmail: "",
    isDocker: false,
    isLocalDocker: false,
    dockerfile: "",
    imageTag: "",
    allowUserNamespaces: false,
    isSSH: false,
    sshShell: "",
    sshReclaimTaskDir: false,
    primaryNetwork: "",
    primaryGwPriority: "",
    additionalNetworks: [],
    dockerMemoryLimit: "",
    dockerMemoryLimitDirty: false,
    dockerTmpSize: "",
    dockerTmpSizeDirty: false,
    dockerLogMaxSize: "",
    dockerLogMaxSizeDirty: false,
    dockerLogMaxFiles: "",
    dockerLogMaxFilesDirty: false,
  };
}

describe("useLLMProxyBindingsState acknowledged saves", () => {
  it("advances the baseline after the first add and clears the dirty revision", () => {
    const { result } = renderHook(() => useLLMProxyBindingsState(profile({})));
    act(() => result.current.setBinding("codex-acp", bindingA));
    expect(result.current.baseline).toEqual({});
    expect(result.current.storedPresent).toBe(false);

    const raw = serializeLLMProxyBindings({ "codex-acp": bindingA });
    act(() => result.current.acknowledgeSave({ [LLM_PROXY_BINDINGS_CONFIG_KEY]: raw }));

    expect(result.current.baseline).toEqual({ "codex-acp": bindingA });
    expect(result.current.storedRaw).toBe(raw);
    expect(result.current.storedPresent).toBe(true);
    expect(result.current.bindings).toEqual({ "codex-acp": bindingA });
  });

  it("writes the explicit empty document after add then remove in one form", () => {
    const { result } = renderHook(() => useLLMProxyBindingsState(profile({})));
    act(() => result.current.setBinding("codex-acp", bindingA));
    const raw = serializeLLMProxyBindings({ "codex-acp": bindingA });
    act(() => result.current.acknowledgeSave({ [LLM_PROXY_BINDINGS_CONFIG_KEY]: raw }));
    act(() => result.current.removeBinding("codex-acp"));

    const config = buildSaveConfig(form(), {}, undefined, {
      storedRaw: result.current.storedRaw,
      storedPresent: result.current.storedPresent,
      baseline: result.current.baseline,
      draft: result.current.bindings,
    });
    expect(config[LLM_PROXY_BINDINGS_CONFIG_KEY]).toBe("{}");
  });

  it("keeps an edit made during a save and remains dirty", () => {
    const { result } = renderHook(() => useLLMProxyBindingsState(profile({})));
    act(() => result.current.setBinding("codex-acp", bindingA));
    act(() => result.current.setBinding("omp-acp", bindingB));
    const rawA = serializeLLMProxyBindings({ "codex-acp": bindingA });
    act(() => result.current.acknowledgeSave({ [LLM_PROXY_BINDINGS_CONFIG_KEY]: rawA }));

    expect(result.current.baseline).toEqual({ "codex-acp": bindingA });
    expect(result.current.bindings).toEqual({ "codex-acp": bindingA, "omp-acp": bindingB });
  });
});

describe("useLLMProxyBindingsState observed updates", () => {
  it("keeps local changes without re-raising the same conflict", () => {
    const rawA = serializeLLMProxyBindings({ "codex-acp": bindingA });
    const rawB = serializeLLMProxyBindings({ "codex-acp": bindingB });
    const { result, rerender } = renderHook(
      ({ config }: { config: Record<string, string> }) => useLLMProxyBindingsState(profile(config)),
      { initialProps: { config: { [LLM_PROXY_BINDINGS_CONFIG_KEY]: rawA } } },
    );
    act(() => result.current.setBinding("codex-acp", bindingB));
    rerender({ config: { [LLM_PROXY_BINDINGS_CONFIG_KEY]: rawB } });
    expect(result.current.conflict).not.toBeNull();

    act(() => result.current.keepLocalConflict());
    expect(result.current.conflict).toBeNull();
    expect(result.current.baseline).toEqual({ "codex-acp": bindingB });
    expect(result.current.storedRaw).toBe(rawB);
    expect(result.current.bindings).toEqual({ "codex-acp": bindingB });

    rerender({ config: { [LLM_PROXY_BINDINGS_CONFIG_KEY]: rawB } });
    expect(result.current.conflict).toBeNull();
  });

  it("clears a conflict when the server returns to the stored document", () => {
    const rawA = serializeLLMProxyBindings({ "codex-acp": bindingA });
    const rawB = serializeLLMProxyBindings({ "codex-acp": bindingB });
    const { result, rerender } = renderHook(
      ({ config }: { config: Record<string, string> }) => useLLMProxyBindingsState(profile(config)),
      { initialProps: { config: { [LLM_PROXY_BINDINGS_CONFIG_KEY]: rawA } } },
    );
    act(() => result.current.setBinding("codex-acp", bindingB));
    rerender({ config: { [LLM_PROXY_BINDINGS_CONFIG_KEY]: rawB } });
    expect(result.current.conflict?.raw).toBe(rawB);

    rerender({ config: { [LLM_PROXY_BINDINGS_CONFIG_KEY]: rawA } });
    expect(result.current.conflict).toBeNull();
    expect(result.current.bindings).toEqual({ "codex-acp": bindingB });
  });
});

describe("useLLMProxyBindingsState document repair", () => {
  it("keeps a cleared malformed document dirty across a profile refresh", () => {
    const invalidRaw = "{not-json";
    const rawC = serializeLLMProxyBindings({ "codex-acp": bindingC });
    const { result, rerender } = renderHook(
      ({ config }: { config: Record<string, string> }) => useLLMProxyBindingsState(profile(config)),
      { initialProps: { config: { [LLM_PROXY_BINDINGS_CONFIG_KEY]: invalidRaw } } },
    );
    expect(result.current.invalid).toBe(true);

    act(() => result.current.clearAll());
    expect(result.current.invalid).toBe(false);
    expect(result.current.bindings).toEqual({});

    rerender({ config: { [LLM_PROXY_BINDINGS_CONFIG_KEY]: rawC } });
    expect(result.current.bindings).toEqual({});
    expect(result.current.conflict?.raw).toBe(rawC);
  });
});

describe("useLLMProxyBindingsState conflict updates", () => {
  it("tracks the latest observed update while a conflict is active", () => {
    const rawA = serializeLLMProxyBindings({ "codex-acp": bindingA });
    const rawB = serializeLLMProxyBindings({ "codex-acp": bindingB });
    const rawC = serializeLLMProxyBindings({ "codex-acp": bindingC });
    const { result, rerender } = renderHook(
      ({ config }: { config: Record<string, string> }) => useLLMProxyBindingsState(profile(config)),
      { initialProps: { config: { [LLM_PROXY_BINDINGS_CONFIG_KEY]: rawA } } },
    );
    act(() => result.current.setBinding("codex-acp", bindingB));
    act(() => result.current.beginSave());
    rerender({ config: { [LLM_PROXY_BINDINGS_CONFIG_KEY]: rawB } });
    expect(result.current.conflict?.raw).toBe(rawB);

    rerender({ config: { [LLM_PROXY_BINDINGS_CONFIG_KEY]: rawC } });
    expect(result.current.conflict?.raw).toBe(rawC);
    expect(result.current.conflict?.bindings).toEqual({ "codex-acp": bindingC });

    act(() => result.current.acknowledgeSave({ [LLM_PROXY_BINDINGS_CONFIG_KEY]: rawA }));
    expect(result.current.conflict?.raw).toBe(rawC);
    act(() => result.current.useObservedConflict());
    expect(result.current.baseline).toEqual({ "codex-acp": bindingC });
  });

  it("keeps a newer observed binding after an in-flight save acknowledges", () => {
    const rawA = serializeLLMProxyBindings({ "codex-acp": bindingA });
    const rawB = serializeLLMProxyBindings({ "codex-acp": bindingB });
    const { result, rerender } = renderHook(
      ({ config }: { config: Record<string, string> }) => useLLMProxyBindingsState(profile(config)),
      { initialProps: { config: { [LLM_PROXY_BINDINGS_CONFIG_KEY]: rawA } } },
    );
    act(() => result.current.setBinding("codex-acp", bindingA));
    act(() => result.current.beginSave());
    rerender({ config: { [LLM_PROXY_BINDINGS_CONFIG_KEY]: rawB } });
    expect(result.current.conflict?.raw).toBe(rawB);

    act(() => result.current.acknowledgeSave({ [LLM_PROXY_BINDINGS_CONFIG_KEY]: rawA }));
    expect(result.current.conflict?.raw).toBe(rawB);
    act(() => result.current.useObservedConflict());
    expect(result.current.baseline).toEqual({ "codex-acp": bindingB });
  });

  it("surfaces a different observed binding while the draft is dirty", () => {
    const rawA = serializeLLMProxyBindings({ "codex-acp": bindingA });
    const rawB = serializeLLMProxyBindings({ "codex-acp": bindingB });
    const { result, rerender } = renderHook(
      ({ config }: { config: Record<string, string> }) => useLLMProxyBindingsState(profile(config)),
      { initialProps: { config: { [LLM_PROXY_BINDINGS_CONFIG_KEY]: rawA } } },
    );
    act(() => result.current.setBinding("codex-acp", bindingB));
    expect(result.current.conflict).toBeNull();

    rerender({ config: { [LLM_PROXY_BINDINGS_CONFIG_KEY]: rawB } });
    expect(result.current.conflict?.raw).toBe(rawB);
    expect(result.current.bindings).toEqual({ "codex-acp": bindingB });

    act(() => result.current.useObservedConflict());
    expect(result.current.bindings).toEqual({ "codex-acp": bindingB });
    expect(result.current.baseline).toEqual({ "codex-acp": bindingB });
    expect(result.current.conflict).toBeNull();
  });
});
