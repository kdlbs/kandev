import type { SliceCreator } from "@/lib/state/slice-creator";
import type { SettingsSlice } from "./types";

type ImmerSet = Parameters<SliceCreator<SettingsSlice>>[0];

export function createSpritesActions(
  set: ImmerSet,
): Pick<
  SettingsSlice,
  | "setSpritesStatus"
  | "setSpritesInstances"
  | "setSpritesLoading"
  | "setSpritesSecretId"
  | "beginSpritesLoad"
  | "setSpritesSnapshot"
  | "setSpritesLoadFailed"
  | "removeSpritesInstance"
> {
  return {
    setSpritesStatus: (status) =>
      set((draft) => {
        draft.sprites.status = status;
        draft.sprites.loaded = true;
      }),
    setSpritesInstances: (instances) =>
      set((draft) => {
        draft.sprites.instances = instances;
        draft.sprites.loaded = true;
      }),
    setSpritesLoading: (loading) =>
      set((draft) => {
        draft.sprites.loading = loading;
      }),
    setSpritesSecretId: (secretId) =>
      set((draft) => {
        if (draft.sprites.secretId === secretId) return;
        draft.sprites.secretId = secretId;
        draft.sprites.status = null;
        draft.sprites.instances = [];
        draft.sprites.loaded = false;
        draft.sprites.loading = false;
        draft.sprites.loadFailed = false;
        draft.sprites.generation += 1;
      }),
    beginSpritesLoad: (secretId, retry = false) => {
      let started: number | null = null;
      set((draft) => {
        const { loaded, loading, loadFailed } = draft.sprites;
        if (draft.sprites.secretId !== secretId || loaded || loading) return;
        if (loadFailed && !retry) return;
        draft.sprites.loading = true;
        started = draft.sprites.generation;
      });
      return started;
    },
    setSpritesSnapshot: (generation, status, instances) =>
      set((draft) => {
        if (draft.sprites.generation !== generation) return;
        draft.sprites.status = status;
        draft.sprites.instances = instances;
        draft.sprites.loaded = true;
        draft.sprites.loading = false;
        draft.sprites.loadFailed = false;
      }),
    setSpritesLoadFailed: (generation, status) =>
      set((draft) => {
        if (draft.sprites.generation !== generation) return;
        if (status) draft.sprites.status = status;
        draft.sprites.loading = false;
        draft.sprites.loadFailed = true;
      }),
    removeSpritesInstance: (name, secretId) =>
      set((draft) => {
        if (secretId !== undefined && draft.sprites.secretId !== secretId) return;
        draft.sprites.instances = draft.sprites.instances.filter(
          (instance) => instance.name !== name,
        );
        if (draft.sprites.status) {
          draft.sprites.status.instance_count = draft.sprites.instances.length;
        }
      }),
  };
}
