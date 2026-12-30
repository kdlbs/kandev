import { describe, expect, it } from "vitest";
import {
  configOptionToModelOptions,
  isModelConfigOption,
  type ModelSelectorOption,
  type SelectConfigOption,
} from "@/components/model-config-selector";
import { t } from "@/lib/i18n";
import { agentProfileId, sessionId, taskId } from "@/lib/types/http";
import type { TaskSession } from "@/lib/types/http";
import {
  sessionCatalogRecordSchema,
  sessionProviderCatalogSchema,
} from "@/lib/types/session-catalog";
import type { SessionCatalogChoice } from "@/lib/types/session-catalog";
import { projectSessionModelChoices } from "./model-selector-catalog-refresh";
import { annotateFallbackOptions, buildModelOptions } from "./model-selector";

const owner = { execution_id: "execution-1", attempt_id: "attempt-1", source_generation: 1 };
const session = {
  id: sessionId("model-session"),
  task_id: taskId("model-task"),
  agent_profile_id: agentProfileId("profile"),
} as TaskSession;

function provider(choices: SessionCatalogChoice[]) {
  return sessionProviderCatalogSchema.parse({
    revision: 1,
    profile_id: "profile",
    owner,
    result: {
      outcome: "complete",
      models: { present: true, supported: true, choices },
      modes: { present: false, supported: false, choices: null },
    },
  });
}

function project(
  choices: SessionCatalogChoice[],
  modelOptions: ModelSelectorOption[],
  configOptions: SelectConfigOption[],
  currentModel: string | null,
) {
  return projectSessionModelChoices({
    session,
    record: undefined,
    sourceOwner: owner,
    provider: provider(choices),
    modelOptions,
    configOptions,
    currentModel,
    providerModelIds: new Set(modelOptions.map((option) => option.id)),
  });
}

describe("current provider model presentation", () => {
  it("keeps the live config rows, showing the id when a description repeats the name", () => {
    const modelConfig: SelectConfigOption = {
      type: "select",
      id: "model",
      category: "model",
      name: "Model",
      currentValue: "gpt-5",
      options: [
        { value: "gpt-5", name: "GPT-5", description: "GPT-5" },
        { value: "claude", name: "Claude", description: "Anthropic model" },
      ],
    };
    const projected = project(
      [
        { id: "gpt-5", name: "GPT-5", description: "GPT-5" },
        { id: "claude", name: "Claude", description: "Anthropic model" },
        { id: "o5", name: "o5", description: "o5" },
      ],
      buildModelOptions(configOptionToModelOptions(modelConfig), "gpt-5"),
      [modelConfig],
      "gpt-5",
    );
    expect(projected.modelOptions.map((option) => [option.id, option.description])).toEqual([
      ["gpt-5", "gpt-5"],
      ["claude", "Anthropic model"],
      ["o5", undefined],
    ]);
  });

  it("keeps a legacy model's usage multiplier and the fallback annotation", () => {
    const suffix = t("settings:modelFallbackSuffix");
    const live = annotateFallbackOptions(
      buildModelOptions(
        [
          { id: "m1", name: "M1", usageMultiplier: "3x" },
          { id: "m2", name: "M2", usageMultiplier: "1x" },
        ],
        "m1",
      ),
      "m1",
    );
    const projected = project(
      [
        { id: "m1", name: "M1" },
        { id: "m2", name: "M2" },
      ],
      live,
      [],
      "m1",
    );
    expect(
      projected.modelOptions.map((option) => [option.id, option.name, option.usageMultiplier]),
    ).toEqual([
      ["m1", `M1 ${suffix}`, "3x"],
      ["m2", "M2", "1x"],
    ]);
    const modelConfig = projected.configOptions.find(isModelConfigOption);
    expect(modelConfig?.options.map((option) => option.name)).toEqual(["M1", "M2"]);
  });

  it("enables an advertised current model the live list had marked gone", () => {
    const projected = project(
      [{ id: "new", name: "New" }],
      buildModelOptions([{ id: "old", name: "Old" }], "new"),
      [],
      "new",
    );
    expect(projected.modelOptions.map((option) => [option.id, !!option.disabled])).toEqual([
      ["new", false],
    ]);
  });

  it("retains an unadvertised current model as unavailable", () => {
    const projected = project(
      [{ id: "m2", name: "M2" }],
      [
        { id: "m1", name: "M1" },
        { id: "m2", name: "M2" },
      ],
      [],
      "m1",
    );
    expect(
      projected.modelOptions.map((option) => [option.id, !!option.disabled, option.disabledReason]),
    ).toEqual([
      ["m2", false, undefined],
      ["m1", true, t("task:sessionCatalogChoiceUnavailable")],
    ]);
  });
});

describe("host-only model refresh marker", () => {
  it("keeps a sentence description intact beside the refresh requirement", () => {
    const record = sessionCatalogRecordSchema.parse({
      version: 1,
      revision: 1,
      owner,
      profile_id: "profile",
      digest: "host",
      disposition: "host_candidates",
      reason: "new_candidates",
      source: "task_probe_v1",
      probe: {
        outcome: "complete",
        models: { present: true, supported: true, choices: null },
        modes: { present: true, supported: true, choices: null },
      },
      models: [
        { id: "new-model", name: "New model", description: "Fast frontier model." },
        { id: "bare-model", name: "Bare model" },
        { id: "live", name: "Live", description: "Advertised model." },
      ],
      modes: [],
    });
    const live = [{ id: "live", name: "Live", description: "Advertised model." }];
    const projected = projectSessionModelChoices({
      session,
      record,
      sourceOwner: owner,
      provider: undefined,
      modelOptions: live,
      configOptions: [],
      currentModel: "live",
      providerModelIds: new Set(["live"]),
    });
    const byId = new Map(projected.modelOptions.map((option) => [option.id, option]));
    const marked = byId.get("new-model")?.description ?? "";
    expect(marked).toContain("Fast frontier model.");
    expect(marked).toContain(
      t("task:sessionCatalogChoiceDescriptionRequiresRefresh", {
        description: "Fast frontier model.",
      }),
    );
    expect(marked).not.toContain("..");
    expect(marked).not.toContain(". R");
    expect(byId.get("bare-model")?.description).toBe(t("task:sessionCatalogChoiceRequiresRefresh"));
    expect(byId.get("live")?.description).toBe("Advertised model.");
    expect(JSON.stringify(projected)).not.toContain("..");
  });
});
