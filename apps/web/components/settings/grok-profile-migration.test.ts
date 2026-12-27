import { describe, expect, it } from "vitest";
import type { AgentProfile } from "@/lib/types/agent-profile";
import {
  grokMigrationHref,
  matchGrokOptions,
  migrateCursorModel,
  omittedSettingKeys,
  parseVariantModelId,
} from "./grok-profile-migration";

function cursorProfile(patch: Partial<AgentProfile>): AgentProfile {
  return {
    model: "grok-4.5",
    cliFlags: [],
    cursorMcpAuthEnabled: false,
    cursorPluginsMcpEnabled: false,
    ...patch,
  } as AgentProfile;
}

const choice = (value: string) => ({ value, name: value });
const advertised = [
  {
    type: "select",
    id: "reasoning_effort",
    name: "Reasoning",
    current_value: "low",
    options: [choice("low"), choice("high")],
  },
];

describe("Grok profile migration", () => {
  // Parity with acpcompat.ParseVariantModelID.
  it("splits a variant ID into model and options", () => {
    expect(parseVariantModelId("grok-4.5[effort=high, fast=true]")).toEqual({
      model: "grok-4.5",
      options: { effort: "high", fast: "true" },
    });
  });

  it.each([
    "grok-4.5",
    "grok-4.5[]",
    "grok-4.5[fast]",
    "grok-4.5[fast=true,fast=false]",
    "[fast=true]",
  ])("leaves %s unchanged", (modelId) => {
    expect(parseVariantModelId(modelId)).toEqual({ model: modelId, options: {} });
  });

  it("lets explicit options win over the variant ID", () => {
    expect(migrateCursorModel("grok-4.5[effort=high,fast=true]", { effort: "low" })).toEqual({
      model: "grok-4.5",
      options: { effort: "low", fast: "true" },
    });
  });

  // @covers AC-AGENTS-GROK-002.2
  it("copies only values Grok advertises and names the rest", () => {
    expect(matchGrokOptions({ effort: "high", fast: "true", thinking: "on" }, advertised)).toEqual({
      applied: { reasoning_effort: "high" },
      dropped: ["fast", "thinking"],
    });
    expect(matchGrokOptions({ effort: "xhigh" }, advertised)).toEqual({
      applied: {},
      dropped: ["effort"],
    });
  });

  // @covers AC-AGENTS-GROK-002.1
  it("names omitted settings without exposing their values", () => {
    const secret = "sk-not-copied";
    const keys = omittedSettingKeys(
      cursorProfile({
        cliFlags: [{ flag: "--force", enabled: true, description: "" }],
        envVars: [{ key: "TOKEN", value: secret }],
        commandPrefix: "sandbox --",
        autoApprove: true,
      }),
    );

    expect(keys).toEqual([
      "agents:grokOmittedRunEverything",
      "agents:grokOmittedEnvVars",
      "agents:grokOmittedCommandPrefix",
      "agents:grokOmittedAutoApprove",
    ]);
    expect(JSON.stringify(keys)).not.toContain(secret);
  });

  it("lists nothing for a profile without Cursor-only settings", () => {
    expect(omittedSettingKeys(cursorProfile({}))).toEqual([]);
  });

  it("carries only the source profile ID in the draft link", () => {
    expect(grokMigrationHref("profile/1")).toBe(
      "/settings/agents/grok-acp?mode=create&from=profile%2F1",
    );
  });
});
