import { test } from "../fixtures/test-base";

/**
 * Keeps a spec's mock-agent sessions on the legacy v1 ACP transport so the
 * fixture can exercise provider extensions that ACP v2 does not carry yet
 * (Claude suggestion/steering extensions, raw vendor notifications, goal/retry
 * session metadata). The host still negotiates v2 first; the mock peer answers
 * as a legacy peer and the production one-time v1 fallback runs.
 */
export function useLegacyMockAgent(): void {
  let release: (() => Promise<void>) | undefined;
  test.beforeAll(async ({ backend }) => {
    release = await backend.useEnv({ E2E_MOCK_AGENT_ACP_V1: "true" });
  });
  test.afterAll(async () => {
    const releaseEnv = release;
    release = undefined;
    await releaseEnv?.();
  });
}
