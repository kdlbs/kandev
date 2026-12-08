import { act, renderHook } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { SettingsSaveContributor } from "../settings-save-provider";

const { discard, loadActiveSessionCount, refreshDetailedSessions, save, registerContributor } =
  vi.hoisted(() => ({
    discard: vi.fn(),
    loadActiveSessionCount: vi.fn(),
    refreshDetailedSessions: vi.fn(),
    save: vi.fn(),
    registerContributor: vi.fn(),
  }));

vi.mock("@/hooks/domains/settings/use-kubernetes-settings", () => ({
  useKubernetesSessionImpact: () => ({ loadActiveSessionCount }),
  useKubernetesSessions: () => ({ refresh: refreshDetailedSessions }),
}));

vi.mock("../settings-save-provider", async (importOriginal) => {
  const original = await importOriginal<typeof import("../settings-save-provider")>();
  return {
    ...original,
    useSettingsSaveContributor: (contributor: SettingsSaveContributor) =>
      registerContributor(contributor),
  };
});

import {
  useExecutorProfileSaveContributor,
  type ExecutorProfileSavePayload,
} from "./use-executor-profile-save-contributor";
import type { AuthModeDraft } from "./use-auth-mode-save-contribution";

const EXECUTOR_ID = "executor-1";
const PROFILE_ID = "profile-1";

beforeEach(() => {
  discard.mockReset();
  loadActiveSessionCount.mockReset().mockResolvedValue(2);
  refreshDetailedSessions.mockReset().mockResolvedValue([]);
  save.mockReset().mockResolvedValue(undefined);
  registerContributor.mockReset();
  vi.stubGlobal(
    "confirm",
    vi.fn(() => true),
  );
});

describe("executor profile auth mode save contribution", () => {
  const basePayload = {
    name: "Default",
    config: { auth_mode: "executor" },
    prepare_script: "",
    cleanup_script: "",
    env_vars: [],
  };
  const pendingAuthMode: AuthModeDraft = { draft: "executor", baseline: null };
  const savedAuthMode: AuthModeDraft = { draft: "executor", baseline: "executor" };

  it("tracks a pending mode and settles without a second dirty state after save", async () => {
    const view = renderHook(
      ({ authMode, payload }: { authMode: AuthModeDraft; payload: ExecutorProfileSavePayload }) =>
        useExecutorProfileSaveContributor({
          executorId: EXECUTOR_ID,
          profileId: PROFILE_ID,
          payload,
          authMode,
          isRemote: true,
          gitIdentityLoaded: true,
          isKubernetes: false,
          canManageKubernetes: true,
          save,
          discard,
        }),
      {
        initialProps: { authMode: pendingAuthMode, payload: basePayload },
      },
    );

    let contributor = registerContributor.mock.calls.at(-1)?.[0] as SettingsSaveContributor;
    expect(contributor.isDirty).toBe(true);

    await act(async () => contributor.save(contributor.revision));
    view.rerender({ authMode: pendingAuthMode, payload: basePayload });
    contributor = registerContributor.mock.calls.at(-1)?.[0] as SettingsSaveContributor;
    expect(contributor.isDirty).toBe(false);

    view.rerender({ authMode: savedAuthMode, payload: basePayload });
    contributor = registerContributor.mock.calls.at(-1)?.[0] as SettingsSaveContributor;
    expect(contributor.isDirty).toBe(false);
  });

  it("keeps a mode change made during an in-flight save dirty", async () => {
    let resolveSave: (() => void) | undefined;
    save.mockImplementation(
      () =>
        new Promise<void>((resolve) => {
          resolveSave = resolve;
        }),
    );
    const managedMode: AuthModeDraft = { draft: "managed", baseline: "managed" };
    const executorMode: AuthModeDraft = { draft: "executor", baseline: "managed" };
    const executorPayload: ExecutorProfileSavePayload = {
      ...basePayload,
      config: { auth_mode: "executor" },
    };
    const managedPayload: ExecutorProfileSavePayload = {
      ...basePayload,
      config: { auth_mode: "managed" },
    };
    const view = renderHook(
      ({ authMode, payload }: { authMode: AuthModeDraft; payload: ExecutorProfileSavePayload }) =>
        useExecutorProfileSaveContributor({
          executorId: EXECUTOR_ID,
          profileId: PROFILE_ID,
          payload,
          authMode,
          isRemote: true,
          gitIdentityLoaded: true,
          isKubernetes: false,
          canManageKubernetes: true,
          save,
          discard,
        }),
      { initialProps: { authMode: managedMode, payload: managedPayload } },
    );
    view.rerender({ authMode: executorMode, payload: executorPayload });
    const contributor = registerContributor.mock.calls.at(-1)?.[0] as SettingsSaveContributor;
    let pending: Promise<void> | undefined;
    act(() => {
      pending = Promise.resolve(contributor.save(contributor.revision));
    });
    view.rerender({ authMode: managedMode, payload: managedPayload });
    act(() => resolveSave?.());
    await act(async () => pending);

    const afterSave = registerContributor.mock.calls.at(-1)?.[0] as SettingsSaveContributor;
    expect(afterSave.isDirty).toBe(true);
  });
});

describe("executor profile retained proxy binding", () => {
  it("settles a retained proxy binding after one unrelated save", async () => {
    const binding =
      '{"codex-acp":{"mode":"a1_static","credentials":[{"route_id":"/openai","secret_id":"secret-1"}]}}';
    const managed: AuthModeDraft = { draft: "managed", baseline: "managed" };
    const payload: ExecutorProfileSavePayload = {
      name: "Default",
      config: { auth_mode: "managed", llm_proxy_bindings: binding },
      prepare_script: "",
      cleanup_script: "",
      env_vars: [],
    };
    const view = renderHook(
      ({ next }: { next: ExecutorProfileSavePayload }) =>
        useExecutorProfileSaveContributor({
          executorId: EXECUTOR_ID,
          profileId: PROFILE_ID,
          payload: next,
          authMode: managed,
          isRemote: true,
          gitIdentityLoaded: true,
          isKubernetes: false,
          canManageKubernetes: true,
          save,
          discard,
        }),
      { initialProps: { next: payload } },
    );

    let contributor = registerContributor.mock.calls.at(-1)?.[0] as SettingsSaveContributor;
    expect(contributor.isDirty).toBe(false);

    view.rerender({ next: { ...payload, name: "Renamed" } });
    contributor = registerContributor.mock.calls.at(-1)?.[0] as SettingsSaveContributor;
    expect(contributor.isDirty).toBe(true);

    await act(async () => contributor.save(contributor.revision));
    expect(save).toHaveBeenCalledOnce();
    expect(save.mock.calls[0]?.[0]).toMatchObject({
      config: { auth_mode: "managed", llm_proxy_bindings: binding },
    });

    contributor = registerContributor.mock.calls.at(-1)?.[0] as SettingsSaveContributor;
    expect(contributor.isDirty).toBe(false);

    view.rerender({
      next: { ...payload, name: "Renamed" },
    });
    contributor = registerContributor.mock.calls.at(-1)?.[0] as SettingsSaveContributor;
    expect(contributor.isDirty).toBe(false);
  });
});

describe("executor profile binding-forced auth mode", () => {
  it("does not dirty an automatic mode when a binding forces managed", async () => {
    const automatic: AuthModeDraft = { draft: null, baseline: null };
    const payload: ExecutorProfileSavePayload = {
      name: "Default",
      config: {
        auth_mode: "managed",
        llm_proxy_bindings:
          '{"codex-acp":{"mode":"a1_static","credentials":[{"route_id":"/openai","secret_id":"secret-1"}]}}',
      },
      prepare_script: "",
      cleanup_script: "",
      env_vars: [],
    };
    const view = renderHook(() =>
      useExecutorProfileSaveContributor({
        executorId: EXECUTOR_ID,
        profileId: PROFILE_ID,
        payload,
        authMode: automatic,
        isRemote: true,
        gitIdentityLoaded: true,
        isKubernetes: false,
        canManageKubernetes: true,
        save,
        discard,
      }),
    );
    let contributor = registerContributor.mock.calls.at(-1)?.[0] as SettingsSaveContributor;
    expect(contributor.isDirty).toBe(false);
    await act(async () => contributor.save(contributor.revision));
    view.rerender();
    contributor = registerContributor.mock.calls.at(-1)?.[0] as SettingsSaveContributor;
    expect(contributor.isDirty).toBe(false);
  });
});

describe("Kubernetes executor profile save contribution", () => {
  it("confirms against authoritative executor impact without refreshing detailed rows", async () => {
    renderHook(() =>
      useExecutorProfileSaveContributor({
        executorId: EXECUTOR_ID,
        profileId: PROFILE_ID,
        payload: {
          name: "Default",
          prepare_script: "",
          cleanup_script: "",
          env_vars: [],
        },
        isRemote: false,
        gitIdentityLoaded: true,
        isKubernetes: true,
        canManageKubernetes: true,
        save,
        discard,
      }),
    );
    const contributor = registerContributor.mock.calls.at(-1)?.[0] as
      | SettingsSaveContributor
      | undefined;
    expect(contributor).toBeDefined();

    await act(async () => contributor?.save(contributor.revision));

    expect(loadActiveSessionCount).toHaveBeenCalledOnce();
    expect(refreshDetailedSessions).not.toHaveBeenCalled();
    expect(save).toHaveBeenCalledOnce();
    expect(contributor?.discard).toBe(discard);
  });
});
