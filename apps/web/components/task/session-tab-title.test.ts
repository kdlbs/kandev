import { describe, expect, it } from "vitest";
import type { AppState } from "@/lib/state/store";
import {
  resolveSessionTabTitle,
  selectKnownModelTitle,
  selectSessionTabTitle,
} from "./session-tab-title";

const SPARK_MODEL_ID = "gpt-5.3-codex-spark";
const SPARK_MODEL_NAME = "GPT-5.3-Codex-Spark";
const DEFAULT_MODEL_ID = "mock-default";
const SESSION_ID = "session-1";
const MOCK_SMART_MODEL_ID = "mock-smart";
const MOCK_SMART_MODEL_NAME = "Mock Smart";
const LIVE_MODEL_ID = "live-model";
const LIVE_MODEL_NAME = "Live Model";
const PERSISTED_MODEL_ID = "persisted-model";
const PERSISTED_MODEL_NAME = "Persisted Model";
const REVIEW_NAME = "Review";
const PROFILE_LABEL = "GPT-5.5 (medium)";

const baseArgs = {
  agentLabel: PROFILE_LABEL,
  activeModelId: null,
  currentModelId: null,
  snapshotModel: null,
  modelOptions: [],
  configOptions: [],
};

function stateFor(session: Record<string, unknown>, modelState: Record<string, unknown> = {}) {
  const id = SESSION_ID;
  return {
    taskSessions: { items: { [id]: { id, agent_profile_id: "profile-1", ...session } } },
    agentProfiles: { items: [{ id: "profile-1", label: "Agent • Profile label" }] },
    sessionModels: { bySessionId: modelState },
    activeModel: { bySessionId: {} },
  } as unknown as AppState;
}

describe("resolveSessionTabTitle", () => {
  it("combines the live model with a custom name", () => {
    expect(
      resolveSessionTabTitle({
        ...baseArgs,
        customName: "reviewer",
        activeModelId: SPARK_MODEL_ID,
        modelOptions: [{ id: SPARK_MODEL_ID, name: SPARK_MODEL_NAME }],
      }),
    ).toBe(`${SPARK_MODEL_NAME} · reviewer`);
  });

  it("replaces only an exact known leading model when live state arrives", () => {
    const customName = "Opus 5.6 · Mobile UX alternatives";
    expect(resolveSessionTabTitle({ ...baseArgs, customName })).toBe(customName);
    const live = {
      ...baseArgs,
      currentModelId: "sonnet",
      modelOptions: [
        { id: "sonnet", name: "Sonnet 5.6" },
        { id: "fast", name: "Mock Fast" },
      ],
    };
    expect(resolveSessionTabTitle({ ...live, customName })).toBe(
      "Sonnet 5.6 · Mobile UX alternatives",
    );
    expect(resolveSessionTabTitle({ ...live, customName: "Mock Fast · 🧭 · review" })).toBe(
      "Sonnet 5.6 · 🧭 · review",
    );
    for (const name of ["My Opus 5.6 · review", "Unknown · review", "Mock Fast · ", "Mock Fast"]) {
      expect(resolveSessionTabTitle({ ...live, customName: name })).toBe(`Sonnet 5.6 · ${name}`);
    }
  });

  it("falls back to derived titles when the custom name is empty or absent", () => {
    expect(resolveSessionTabTitle({ ...baseArgs, customName: "" })).toBe(PROFILE_LABEL);
    expect(resolveSessionTabTitle({ ...baseArgs, customName: null })).toBe(PROFILE_LABEL);
  });

  it("uses an explicitly selected model over the saved profile label", () => {
    expect(
      resolveSessionTabTitle({
        ...baseArgs,
        activeModelId: SPARK_MODEL_ID,
        modelOptions: [{ id: SPARK_MODEL_ID, name: SPARK_MODEL_NAME }],
      }),
    ).toBe(SPARK_MODEL_NAME);
  });

  it("uses the authoritative current model over the saved profile label", () => {
    expect(
      resolveSessionTabTitle({
        ...baseArgs,
        currentModelId: SPARK_MODEL_ID,
        modelOptions: [{ id: SPARK_MODEL_ID, name: SPARK_MODEL_NAME }],
      }),
    ).toBe(SPARK_MODEL_NAME);
  });

  it("prefers the authoritative current model over a contradictory model option", () => {
    expect(
      resolveSessionTabTitle({
        ...baseArgs,
        currentModelId: SPARK_MODEL_ID,
        configOptions: [
          {
            type: "select",
            id: "model",
            name: "Model",
            currentValue: DEFAULT_MODEL_ID,
            options: [
              { value: DEFAULT_MODEL_ID, name: "Mock Default" },
              { value: SPARK_MODEL_ID, name: SPARK_MODEL_NAME },
            ],
          },
        ],
      }),
    ).toBe(SPARK_MODEL_NAME);
  });

  it("prefers a provider-updated model config over a stale active model", () => {
    expect(
      resolveSessionTabTitle({
        ...baseArgs,
        activeModelId: DEFAULT_MODEL_ID,
        configOptions: [
          {
            type: "select",
            id: "model",
            name: "Model",
            currentValue: SPARK_MODEL_ID,
            options: [
              { value: DEFAULT_MODEL_ID, name: "Mock Default" },
              { value: SPARK_MODEL_ID, name: SPARK_MODEL_NAME },
            ],
          },
        ],
      }),
    ).toBe(SPARK_MODEL_NAME);
  });
});

describe("resolveSessionTabTitle model name precedence", () => {
  const CATALOG_MODEL_ID = "model-m";
  const CATALOG_MODEL_NAME = "Model M";
  const CONFIG_MODEL_ID = "model-n";
  const CONFIG_MODEL_NAME = "Model N";
  const UNLISTED_MODEL_ID = "model-x";

  function modelConfig(value: string, name: string) {
    return {
      type: "select" as const,
      id: "model",
      name: "Model",
      currentValue: value,
      options: [{ value, name }],
    };
  }

  it("keeps the catalog name when the model config option lists other models", () => {
    expect(
      resolveSessionTabTitle({
        ...baseArgs,
        currentModelId: CATALOG_MODEL_ID,
        modelOptions: [{ id: CATALOG_MODEL_ID, name: CATALOG_MODEL_NAME }],
        configOptions: [modelConfig(CONFIG_MODEL_ID, CONFIG_MODEL_NAME)],
      }),
    ).toBe(CATALOG_MODEL_NAME);
  });

  it("prefers the catalog name over a different config option name for the same model", () => {
    expect(
      resolveSessionTabTitle({
        ...baseArgs,
        currentModelId: CATALOG_MODEL_ID,
        modelOptions: [{ id: CATALOG_MODEL_ID, name: CATALOG_MODEL_NAME }],
        configOptions: [modelConfig(CATALOG_MODEL_ID, "Config Name")],
      }),
    ).toBe(CATALOG_MODEL_NAME);
  });

  it("uses the config option name when the catalog does not list the model", () => {
    expect(
      resolveSessionTabTitle({
        ...baseArgs,
        currentModelId: CATALOG_MODEL_ID,
        modelOptions: [],
        configOptions: [modelConfig(CATALOG_MODEL_ID, CATALOG_MODEL_NAME)],
      }),
    ).toBe(CATALOG_MODEL_NAME);
  });

  it("falls back to the model ID when neither the catalog nor the config option names it", () => {
    expect(
      resolveSessionTabTitle({
        ...baseArgs,
        currentModelId: UNLISTED_MODEL_ID,
        modelOptions: [{ id: CATALOG_MODEL_ID, name: CATALOG_MODEL_NAME }],
        configOptions: [modelConfig(CONFIG_MODEL_ID, CONFIG_MODEL_NAME)],
      }),
    ).toBe(UNLISTED_MODEL_ID);
  });

  it("labels the same model identically before and after hydration", () => {
    const metadata = {
      acp_model_state: {
        current_model_id: CATALOG_MODEL_ID,
        models: [{ model_id: CATALOG_MODEL_ID, name: CATALOG_MODEL_NAME }],
      },
    };
    const unopened = stateFor({ metadata });
    const opened = stateFor(
      { metadata },
      {
        [SESSION_ID]: {
          currentModelId: CATALOG_MODEL_ID,
          models: [{ modelId: CATALOG_MODEL_ID, name: CATALOG_MODEL_NAME }],
          configOptions: [modelConfig(CONFIG_MODEL_ID, CONFIG_MODEL_NAME)],
        },
      },
    );

    expect(selectSessionTabTitle(unopened, SESSION_ID)).toBe(CATALOG_MODEL_NAME);
    expect(selectSessionTabTitle(opened, SESSION_ID)).toBe(CATALOG_MODEL_NAME);
  });
});

describe("selectSessionTabTitle", () => {
  it("uses persisted model metadata when a named session has no live store entry", () => {
    const state = stateFor({
      name: "Opus 5.6 · Mobile UX alternatives",
      metadata: {
        acp_model_state: {
          current_model_id: MOCK_SMART_MODEL_ID,
          models: [{ model_id: MOCK_SMART_MODEL_ID, name: MOCK_SMART_MODEL_NAME }],
        },
      },
    });

    expect(selectSessionTabTitle(state, SESSION_ID)).toBe(
      `${MOCK_SMART_MODEL_NAME} · Mobile UX alternatives`,
    );
  });

  it("keeps live model state authoritative over persisted metadata", () => {
    const named = stateFor(
      {
        name: REVIEW_NAME,
        metadata: {
          acp_model_state: {
            current_model_id: "metadata-model",
            models: [{ model_id: "metadata-model", name: "Metadata Model" }],
          },
        },
      },
      {
        [SESSION_ID]: {
          currentModelId: LIVE_MODEL_ID,
          models: [{ modelId: LIVE_MODEL_ID, name: LIVE_MODEL_NAME }],
          configOptions: [],
        },
      },
    );
    expect(selectSessionTabTitle(named, SESSION_ID)).toBe(`${LIVE_MODEL_NAME} · ${REVIEW_NAME}`);
  });
});

describe("selectSessionTabTitle persisted model labels", () => {
  /** @covers AC-UI-SESSION-MODEL-LABELS-001.4 */
  it("labels an unnamed session with its running model before and after hydration", () => {
    const metadata = {
      acp_model_state: {
        current_model_id: PERSISTED_MODEL_ID,
        models: [{ model_id: PERSISTED_MODEL_ID, name: PERSISTED_MODEL_NAME }],
      },
    };
    const liveEntry = (modelId: string, name: string) => ({
      [SESSION_ID]: { currentModelId: modelId, models: [{ modelId, name }], configOptions: [] },
    });
    const unopened = stateFor({ metadata });
    const opened = stateFor({ metadata }, liveEntry(PERSISTED_MODEL_ID, PERSISTED_MODEL_NAME));
    const switched = stateFor({ metadata }, liveEntry(LIVE_MODEL_ID, LIVE_MODEL_NAME));

    expect(selectSessionTabTitle(unopened, SESSION_ID)).toBe(PERSISTED_MODEL_NAME);
    expect(selectSessionTabTitle(opened, SESSION_ID)).toBe(PERSISTED_MODEL_NAME);
    expect(selectSessionTabTitle(switched, SESSION_ID)).toBe(LIVE_MODEL_NAME);
  });

  it("separates an unknown model from the profile fallback", () => {
    const unknown = stateFor({ agent_profile_snapshot: { model: PERSISTED_MODEL_ID } });
    expect(selectKnownModelTitle(unknown, SESSION_ID)).toBeNull();
    expect(selectSessionTabTitle(unknown, SESSION_ID)).toBe("Profile label");
  });

  it("prefers a live active model to the model persisted in the summary", () => {
    const state = stateFor({
      name: REVIEW_NAME,
      metadata: {
        acp_model_state: {
          current_model_id: PERSISTED_MODEL_ID,
          models: [{ model_id: PERSISTED_MODEL_ID, name: PERSISTED_MODEL_NAME }],
        },
      },
    });
    state.activeModel.bySessionId[SESSION_ID] = "active-model";

    expect(selectSessionTabTitle(state, SESSION_ID)).toBe(`active-model · ${REVIEW_NAME}`);
  });

  it("keeps a live model config value authoritative when its current model ID is empty", () => {
    const state = stateFor(
      {
        name: REVIEW_NAME,
        metadata: {
          acp_model_state: {
            current_model_id: PERSISTED_MODEL_ID,
            models: [{ model_id: PERSISTED_MODEL_ID, name: PERSISTED_MODEL_NAME }],
          },
        },
      },
      {
        [SESSION_ID]: {
          currentModelId: "",
          models: [{ modelId: LIVE_MODEL_ID, name: LIVE_MODEL_NAME }],
          configOptions: [
            {
              type: "select",
              id: "model",
              name: "Model",
              currentValue: LIVE_MODEL_ID,
              options: [
                { value: LIVE_MODEL_ID, name: LIVE_MODEL_NAME },
                { value: PERSISTED_MODEL_ID, name: PERSISTED_MODEL_NAME },
              ],
            },
          ],
        },
      },
    );

    expect(selectSessionTabTitle(state, SESSION_ID)).toBe(`${LIVE_MODEL_NAME} · ${REVIEW_NAME}`);
  });

  it("preserves a previous model prefix absent from summary metadata", () => {
    const state = stateFor({
      name: "Mock Fast · Review",
      metadata: {
        acp_model_state: {
          current_model_id: MOCK_SMART_MODEL_ID,
          models: [{ model_id: MOCK_SMART_MODEL_ID, name: MOCK_SMART_MODEL_NAME }],
        },
      },
    });

    expect(selectSessionTabTitle(state, SESSION_ID)).toBe(
      `${MOCK_SMART_MODEL_NAME} · Mock Fast · Review`,
    );
  });
});

describe("selectSessionTabTitle provider-restored policies", () => {
  it("uses the provider-restored model instead of saved overrides", () => {
    const state = stateFor({
      name: REVIEW_NAME,
      metadata: {
        runtime_config_overrides: { model: PERSISTED_MODEL_ID },
        acp_model_state: {
          settings_policy: "provider_restored",
          current_model_id: "restored-model",
          models: [
            { model_id: PERSISTED_MODEL_ID, name: PERSISTED_MODEL_NAME },
            { model_id: "restored-model", name: "Restored Model" },
          ],
        },
      },
    });

    expect(selectSessionTabTitle(state, SESSION_ID)).toBe(`Restored Model · ${REVIEW_NAME}`);
  });

  it("does not revive a saved override when the provider-restored model is unknown", () => {
    const state = stateFor({
      name: REVIEW_NAME,
      metadata: {
        runtime_config_overrides: { model: PERSISTED_MODEL_ID },
        acp_model_state: {
          settings_policy: "provider_restored",
          current_model_id: "",
          models: [{ model_id: PERSISTED_MODEL_ID, name: PERSISTED_MODEL_NAME }],
        },
      },
    });

    expect(selectSessionTabTitle(state, SESSION_ID)).toBe(REVIEW_NAME);
  });
});

describe("resolveSessionTabTitle fallbacks", () => {
  it("excludes non-model config selections from the title", () => {
    expect(
      resolveSessionTabTitle({
        ...baseArgs,
        agentLabel: null,
        activeModelId: SPARK_MODEL_ID,
        configOptions: [
          {
            type: "select",
            id: "mode",
            name: "Mode",
            currentValue: "default",
            options: [
              { value: "default", name: "Default" },
              { value: "plan", name: "Plan" },
            ],
          },
          {
            type: "select",
            id: "model",
            name: "Model",
            currentValue: SPARK_MODEL_ID,
            options: [
              { value: "gpt-5.5", name: "GPT-5.5" },
              { value: SPARK_MODEL_ID, name: SPARK_MODEL_NAME },
            ],
          },
          {
            type: "select",
            id: "effort",
            name: "Effort",
            currentValue: "high",
            options: [
              { value: "medium", name: "Medium" },
              { value: "high", name: "High" },
            ],
          },
        ],
      }),
    ).toBe(SPARK_MODEL_NAME);
  });

  it("falls back to the agent label when live model state is unavailable", () => {
    expect(resolveSessionTabTitle(baseArgs)).toBe(PROFILE_LABEL);
  });

  it("falls back to currentModelId when active model id is missing", () => {
    expect(
      resolveSessionTabTitle({
        ...baseArgs,
        agentLabel: null,
        currentModelId: SPARK_MODEL_ID,
        modelOptions: [{ id: SPARK_MODEL_ID, name: SPARK_MODEL_NAME }],
      }),
    ).toBe(SPARK_MODEL_NAME);
  });

  it("falls back to snapshot model when both agent and live model states are unavailable", () => {
    expect(
      resolveSessionTabTitle({
        ...baseArgs,
        agentLabel: null,
        snapshotModel: SPARK_MODEL_ID,
        modelOptions: [{ id: SPARK_MODEL_ID, name: SPARK_MODEL_NAME }],
      }),
    ).toBe(SPARK_MODEL_NAME);
  });

  it("keeps the agent label over the start-time snapshot model", () => {
    expect(
      resolveSessionTabTitle({
        ...baseArgs,
        snapshotModel: "gpt-5.5",
      }),
    ).toBe(PROFILE_LABEL);
  });
});
