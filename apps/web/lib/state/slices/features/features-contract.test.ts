import { readFile } from "node:fs/promises";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";

import { defaultFeatureFlags } from "./types";

const backendConfigPath = resolve(process.cwd(), "../backend/internal/common/config/config.go");

function backendFeatureKeys(source: string): string[] {
  const structBody = source.match(/type FeaturesConfig struct \{([\s\S]*?)\n\}/)?.[1];
  if (!structBody) {
    throw new Error("FeaturesConfig declaration not found in backend config");
  }

  return Array.from(structBody.matchAll(/json:"([^",]+)(?:,[^"]*)?"/g), (match) => match[1]).sort();
}

describe("feature flag repository contract", () => {
  it("omits the graduated interrupted-conversation continuation flag", () => {
    expect(defaultFeatureFlags).not.toHaveProperty("providerInterruptionContinuation");
  });
  it("omits retired Office session identity from frontend defaults", () => {
    expect(defaultFeatureFlags).not.toHaveProperty("officeSessionIdentity");
  });

  it("omits the retired LSP browser continuity toggle", () => {
    expect(defaultFeatureFlags).not.toHaveProperty("lspBrowserContinuity");
  });
  it("omits the retired environment setup toggle", () => {
    expect(defaultFeatureFlags).not.toHaveProperty("environmentSetup");
  });

  it("keeps dynamic agent routing disabled by default", () => {
    expect(defaultFeatureFlags.dynamicAgentRouting).toBe(false);
  });

  it("omits the retired dynamic circuit backoff toggle", () => {
    expect(defaultFeatureFlags).not.toHaveProperty("dynamicCircuitBackoffEscalation");
  });

  it("waits for the backend before exposing canvases", () => {
    expect(defaultFeatureFlags.canvases).toBe(false);
  });

  it("keeps Integrated control opt-in in the frontend", () => {
    expect(defaultFeatureFlags.integratedControl).toBe(false);
  });

  it("omits the graduated background work flag", () => {
    expect(defaultFeatureFlags).not.toHaveProperty("agentBackgroundWork");
  });

  it("omits the graduated ACP v2 and OpenCode plugin defaults", () => {
    expect(defaultFeatureFlags).not.toHaveProperty("acpV2");
    expect(defaultFeatureFlags).not.toHaveProperty("opencodePlugin");
  });

  it("keeps Agent Projects disabled by default", () => {
    expect(defaultFeatureFlags.agentProjects).toBe(false);
  });

  it("omits the graduated remote executor plugins flag", () => {
    expect(defaultFeatureFlags).not.toHaveProperty("remoteExecutorPlugins");
  });

  it("omits the retired tier and Office verdict switches", () => {
    expect(defaultFeatureFlags).not.toHaveProperty("dynamicProfileTiers");
    expect(defaultFeatureFlags).not.toHaveProperty("officeAgentErrorSessionVerdict");
  });

  it("keeps frontend defaults equal to backend FeaturesConfig JSON keys", async () => {
    const backendConfig = await readFile(backendConfigPath, "utf8");

    expect(Object.keys(defaultFeatureFlags).sort()).toEqual(backendFeatureKeys(backendConfig));
  });
});
