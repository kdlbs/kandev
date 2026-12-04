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
          executorId: "executor-1",
          profileId: "profile-1",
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
});

describe("Kubernetes executor profile save contribution", () => {
  it("confirms against authoritative executor impact without refreshing detailed rows", async () => {
    renderHook(() =>
      useExecutorProfileSaveContributor({
        executorId: "executor-1",
        profileId: "profile-1",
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
