import { test as base } from "../../fixtures/test-base";

export { expect } from "../../fixtures/test-base";

// These scenarios insert historical turn and step rows directly so they can
// exercise the native report deterministically. Retained publication has its
// own integration fixture that admits observations through the Host path.
export const test = base.extend<{ nativeWorkflowUsage: void }>({
  nativeWorkflowUsage: [
    async ({ backend }, use) => {
      const restore = await backend.useEnv({ KANDEV_FEATURES_USAGE_HISTORY: "false" });
      try {
        await use();
      } finally {
        await restore();
      }
    },
    { auto: true },
  ],
});
