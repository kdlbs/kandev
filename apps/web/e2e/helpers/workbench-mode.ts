import type { BackendContext } from "../fixtures/backend";

/** Turns on the workspace app switches and Home cards, which ship off. */
export const WORKBENCH_ENV = { KANDEV_FEATURES_WORKBENCH: "true" };

type WorkerHook = (run: (fixtures: { backend: BackendContext }) => Promise<void>) => void;

/** Runs the calling file's tests with those features on, then restores the default. */
export function useWorkbenchMode(hooks: { beforeAll: WorkerHook; afterAll: WorkerHook }): void {
  let release: (() => Promise<void>) | undefined;
  hooks.beforeAll(async ({ backend }) => {
    release = await backend.useEnv(WORKBENCH_ENV);
  });
  // Playwright reads the fixture names from this signature.
  hooks.afterAll(async ({ backend: _backend }) => {
    await release?.();
  });
}
