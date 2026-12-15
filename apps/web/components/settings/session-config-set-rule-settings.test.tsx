import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import type { AvailableAgent } from "@/lib/types/http";
import { __resetModelConfigResolutionCache } from "@/hooks/domains/settings/use-dynamic-models";
import { SessionConfigSetRuleSettings } from "./workflow-session-config-rule-card";

const AGENT = "codex";

vi.mock("@/lib/api/domains/settings-api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/lib/api/domains/settings-api")>()),
  resolveAgentModelConfig: vi.fn(async (_agent: string, request: { model: string }) => ({
    agent_name: AGENT,
    model: request.model,
    status: "ok",
    config_options: [],
    error: null,
  })),
}));

const agents = [
  {
    name: AGENT,
    display_name: "Codex",
    model_config: {
      default_model: "model-a",
      current_model_id: "model-a",
      available_models: [
        { id: "model-a", name: "Model A" },
        { id: "model-b", name: "Model B" },
      ],
      config_options: [
        {
          type: "select",
          id: "model",
          name: "Model",
          category: "model",
          current_value: "model-a",
          options: [
            { value: "model-a", name: "Model A" },
            { value: "model-b", name: "Model B" },
          ],
        },
      ],
      supports_dynamic_models: false,
    },
  },
] as unknown as AvailableAgent[];

afterEach(() => {
  cleanup();
  __resetModelConfigResolutionCache();
});

function renderSettings(model: string | undefined, inheritUnsetModel: boolean) {
  render(
    <SessionConfigSetRuleSettings
      rule={{ agent_name: AGENT, operation: "set", ...(model ? { model } : {}) }}
      index={0}
      availableAgents={agents}
      readOnly={false}
      inheritUnsetModel={inheritUnsetModel}
      onChange={vi.fn()}
      onResolutionPendingChange={vi.fn()}
    />,
  );
  return screen.getByRole("button", { name: `Settings for ${AGENT}` });
}

describe("SessionConfigSetRuleSettings", () => {
  it("shows the agent's model when a step rule names none", () => {
    expect(renderSettings(undefined, false).textContent).toContain("Model A");
  });

  it("shows no model when an unset model is inherited", () => {
    const trigger = renderSettings(undefined, true);
    expect(trigger.textContent).not.toContain("Model A");
    expect(trigger.textContent).toContain("Choose model and session settings");
  });

  it("shows a chosen model when an unset model would be inherited", () => {
    expect(renderSettings("model-b", true).textContent).toContain("Model B");
  });
});
