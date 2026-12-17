import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { WorkflowMovePreviewDefaults } from "@/lib/api/domains/kanban-api";
import { WorkflowMoveStepSettings } from "./workflow-move-step-settings";
import {
  EMPTY_STEP_SETTINGS,
  stepSettingsOverrideCount,
  stepSettingsProfilePatch,
  type WorkflowMoveStepSettingsDraft,
} from "./workflow-move-step-settings-model";

const TASK_ID = "task-1";
const SETTINGS_TOGGLE = "workflow-move-step-settings-toggle";
const CLAUDE_PROFILE = { id: "p-claude", agent_name: "claude", cli_passthrough: false };
const CLAUDE_FAST_PROFILE = { id: "p-claude-fast", agent_name: "claude", cli_passthrough: false };
const CODEX_PROFILE = { id: "p-codex", agent_name: "codex", cli_passthrough: false };
const PASSTHROUGH_PROFILE = { id: "p-tui", agent_name: "claude", cli_passthrough: true };

const state = vi.hoisted(() => ({
  taskOverview: { byId: {} as Record<string, { isFromOffice?: boolean }> },
  agentProfiles: { items: [] as unknown[] },
}));

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (s: typeof state) => unknown) => selector(state),
}));
vi.mock("@/hooks/domains/settings/use-available-agents", () => ({
  useAvailableAgents: () => ({
    items: [{ name: "claude", model_config: { available_modes: [{ id: "plan", name: "Plan" }] } }],
  }),
}));
vi.mock("./handoff-profile-menu-items", () => ({
  useHandoffProfiles: () => [{ id: CLAUDE_PROFILE.id, label: "Claude", disabled: false }],
  HandoffProfileLabel: ({ profile }: { profile: { label: string } }) => <>{profile.label}</>,
}));
vi.mock("@/components/settings/workflow-session-config-rule-card", () => ({
  SessionConfigSetRuleSettings: () => <div data-testid="model-config-selector" />,
}));

afterEach(() => {
  cleanup();
  state.taskOverview.byId = {};
  state.agentProfiles.items = [];
});

function previewDefaults(profileId = CLAUDE_PROFILE.id): WorkflowMovePreviewDefaults {
  return {
    profile_id: profileId,
    model: { known: true, id: "opus" },
    plan_mode: { known: true, enabled: false },
    auto_start: { known: true, enabled: true },
  };
}

const MODEL_SELECTOR = "model-config-selector";
const MODE_SELECT = "workflow-move-session-mode";

function renderSettings(
  settings: WorkflowMoveStepSettingsDraft = EMPTY_STEP_SETTINGS,
  defaults: WorkflowMovePreviewDefaults = previewDefaults(),
) {
  const onChange = vi.fn();
  render(
    <WorkflowMoveStepSettings
      taskId={TASK_ID}
      settings={settings}
      onChange={onChange}
      defaults={defaults}
      isTouchSurface={false}
    />,
  );
  fireEvent.click(screen.getByTestId(SETTINGS_TOGGLE));
  return onChange;
}

describe("WorkflowMoveStepSettings for a first start", () => {
  // AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003.5
  it("hides Mode and drops a drafted mode for a first start", () => {
    state.agentProfiles.items = [CLAUDE_PROFILE];
    const onChange = vi.fn();
    render(
      <WorkflowMoveStepSettings
        taskId={TASK_ID}
        settings={{ ...EMPTY_STEP_SETTINGS, sessionMode: "plan" }}
        onChange={onChange}
        defaults={previewDefaults()}
        sessionless
        isTouchSurface={false}
      />,
    );
    fireEvent.click(screen.getByTestId(SETTINGS_TOGGLE));
    expect(screen.getByTestId(MODEL_SELECTOR)).toBeTruthy();
    expect(screen.queryByTestId(MODE_SELECT)).toBeNull();
    expect(onChange).toHaveBeenCalledWith({ sessionMode: "" });
  });
});

describe("WorkflowMoveStepSettings", () => {
  it("is hidden for Office tasks", () => {
    state.taskOverview.byId[TASK_ID] = { isFromOffice: true };
    render(
      <WorkflowMoveStepSettings
        taskId={TASK_ID}
        settings={EMPTY_STEP_SETTINGS}
        onChange={vi.fn()}
        isTouchSurface={false}
      />,
    );
    expect(screen.queryByTestId("workflow-move-step-settings")).toBeNull();
  });

  it("offers model and mode controls for a configurable recipient", () => {
    state.agentProfiles.items = [CLAUDE_PROFILE];
    renderSettings();
    expect(screen.getByTestId(MODEL_SELECTOR)).toBeTruthy();
    expect(screen.getByTestId(MODE_SELECT)).toBeTruthy();
  });

  it("hides model and mode controls for a passthrough recipient", () => {
    state.agentProfiles.items = [PASSTHROUGH_PROFILE];
    renderSettings(EMPTY_STEP_SETTINGS, previewDefaults(PASSTHROUGH_PROFILE.id));
    expect(screen.queryByTestId(MODEL_SELECTOR)).toBeNull();
    expect(screen.queryByTestId(MODE_SELECT)).toBeNull();
    expect(screen.getByTestId("workflow-move-plan-mode")).toBeTruthy();
  });

  it("keeps the recipient's controls while the preview reloads", () => {
    state.agentProfiles.items = [CLAUDE_PROFILE];
    const props = {
      taskId: TASK_ID,
      settings: EMPTY_STEP_SETTINGS,
      onChange: vi.fn(),
      isTouchSurface: false,
    };
    const { rerender } = render(
      <WorkflowMoveStepSettings {...props} defaults={previewDefaults()} />,
    );
    fireEvent.click(screen.getByTestId(SETTINGS_TOGGLE));
    rerender(<WorkflowMoveStepSettings {...props} pending />);
    expect(screen.getByTestId(MODEL_SELECTOR)).toBeTruthy();
  });

  it("names each control by its label", () => {
    state.agentProfiles.items = [CLAUDE_PROFILE];
    renderSettings();
    expect(screen.getByRole("combobox", { name: "Agent profile" })).toBeTruthy();
    expect(screen.getByRole("combobox", { name: "Mode" })).toBeTruthy();
    expect(screen.getByRole("group", { name: "Model" })).toBeTruthy();
  });

  // AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.7
  it("opens each control on the predicted default", () => {
    state.agentProfiles.items = [CLAUDE_PROFILE];
    renderSettings();
    expect(screen.getByRole("combobox", { name: "Agent profile" }).textContent).toBe("Claude");
    expect(screen.getByTestId("workflow-move-plan-mode-off").getAttribute("data-state")).toBe("on");
    expect(screen.getByTestId("workflow-move-start-agent-on").getAttribute("data-state")).toBe(
      "on",
    );
  });

  // AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.4
  it("sends only changes from the default and counts them", () => {
    state.agentProfiles.items = [CLAUDE_PROFILE];
    const onChange = renderSettings({ ...EMPTY_STEP_SETTINGS, planMode: true });
    fireEvent.click(screen.getByTestId("workflow-move-start-agent-off"));
    expect(onChange).toHaveBeenLastCalledWith({ autoStart: false });
    fireEvent.click(screen.getByTestId("workflow-move-plan-mode-reset"));
    expect(onChange).toHaveBeenLastCalledWith({ planMode: undefined });
    expect(screen.getByTestId(SETTINGS_TOGGLE).textContent).toContain("1");
  });

  it("shows Step default when the preview cannot predict a setting", () => {
    state.agentProfiles.items = [CLAUDE_PROFILE];
    renderSettings(EMPTY_STEP_SETTINGS, {
      ...previewDefaults(),
      auto_start: { known: false, enabled: false },
    });
    expect(screen.getByTestId("workflow-move-start-agent-on").getAttribute("data-state")).toBe(
      "off",
    );
    expect(
      screen.getByTestId("workflow-move-start-agent").closest("[data-changed]")?.textContent,
    ).toContain("Step default");
  });

  // AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.4
  it("clears an On/Off choice once the default changes to the chosen value", () => {
    const onChange = renderSettings({ ...EMPTY_STEP_SETTINGS, autoStart: true, planMode: true });
    expect(onChange).toHaveBeenCalledWith({ autoStart: undefined });
  });
});

describe("WorkflowMoveStepSettings changes", () => {
  // AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.9
  it("marks only changed controls and resets each one", () => {
    state.agentProfiles.items = [CLAUDE_PROFILE];
    const onChange = renderSettings({
      ...EMPTY_STEP_SETTINGS,
      sessionMode: "plan",
      autoStart: false,
    });
    const changed = (testId: string) =>
      screen.getByTestId(testId).closest("[data-changed]")?.getAttribute("data-changed");
    expect(changed(MODE_SELECT)).toBe("true");
    expect(changed("workflow-move-start-agent")).toBe("true");
    expect(changed("workflow-move-plan-mode")).toBe("false");
    expect(changed("workflow-move-agent-profile")).toBe("false");
    expect(screen.queryByTestId("workflow-move-plan-mode-reset")).toBeNull();

    const resets = screen.getAllByRole("button", { name: "Use step default" });
    expect(resets).toHaveLength(2);
    fireEvent.click(screen.getByTestId("workflow-move-session-mode-reset"));
    expect(onChange).toHaveBeenLastCalledWith({ sessionMode: "" });
  });

  // AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.9
  it("offers Reset all only while something is changed", () => {
    state.agentProfiles.items = [CLAUDE_PROFILE];
    renderSettings();
    expect(screen.queryByRole("button", { name: "Reset all" })).toBeNull();
    cleanup();

    const changed = { ...EMPTY_STEP_SETTINGS, model: "sonnet", planMode: true, autoStart: false };
    const onChange = renderSettings(changed);
    expect(screen.getByTestId(SETTINGS_TOGGLE).textContent).toContain("3 changed");
    fireEvent.click(screen.getByRole("button", { name: "Reset all" }));
    const merged = { ...changed, ...onChange.mock.lastCall?.[0] };
    expect(stepSettingsOverrideCount(merged)).toBe(0);
  });

  // AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.10
  it("explains a Start agent default that a session switch causes", () => {
    state.agentProfiles.items = [CLAUDE_PROFILE];
    const hint = "On because this move switches to another agent session.";
    renderSettings();
    expect(screen.queryByText(hint)).toBeNull();
    cleanup();

    renderSettings(EMPTY_STEP_SETTINGS, {
      ...previewDefaults(),
      auto_start: { known: true, enabled: true, reason: "session_switch" },
    });
    expect(screen.getByText(hint)).toBeTruthy();
  });
});

describe("stepSettingsProfilePatch", () => {
  const profiles = [CLAUDE_PROFILE, CLAUDE_FAST_PROFILE, CODEX_PROFILE];
  const drafted: WorkflowMoveStepSettingsDraft = {
    ...EMPTY_STEP_SETTINGS,
    model: "opus",
    configOptions: { effort: "high" },
    sessionMode: "plan",
  };

  it("keeps model settings when the agent family is unchanged", () => {
    expect(
      stepSettingsProfilePatch(profiles, drafted, CLAUDE_FAST_PROFILE.id, CLAUDE_PROFILE.id),
    ).toEqual({ agentProfileId: CLAUDE_FAST_PROFILE.id });
  });

  it("clears model settings when the agent family changes", () => {
    expect(
      stepSettingsProfilePatch(profiles, drafted, CODEX_PROFILE.id, CLAUDE_PROFILE.id),
    ).toEqual({
      agentProfileId: CODEX_PROFILE.id,
      model: "",
      configOptions: {},
      sessionMode: "",
    });
  });

  it("clears model settings when the recipient uses passthrough", () => {
    expect(
      stepSettingsProfilePatch(
        [...profiles, PASSTHROUGH_PROFILE],
        drafted,
        PASSTHROUGH_PROFILE.id,
        CLAUDE_PROFILE.id,
      ),
    ).toEqual({
      agentProfileId: PASSTHROUGH_PROFILE.id,
      model: "",
      configOptions: {},
      sessionMode: "",
    });
  });

  it("compares a reset to the step default recipient", () => {
    const overridden = { ...drafted, agentProfileId: CODEX_PROFILE.id };
    expect(stepSettingsProfilePatch(profiles, overridden, "", CLAUDE_PROFILE.id)).toEqual({
      agentProfileId: "",
      model: "",
      configOptions: {},
      sessionMode: "",
    });
  });
});
