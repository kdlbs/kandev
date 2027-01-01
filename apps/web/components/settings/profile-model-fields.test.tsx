import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { useState } from "react";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ModelPicker, type ProfileFormData } from "./profile-model-fields";
import { useCopilotFusionPicker } from "./copilot-fusion-field";
import { ModelDiscoveryNote } from "./model-discovery-note";
import type { ModelDiscovery, ModelEntry } from "@/lib/types/http";

afterEach(cleanup);

const startModelAria = "Start model";
const goneLabel = "No longer available; select a different model";
const discoveryNoteTestId = "model-discovery-note";
const customModelId = "claude-opus-5-5";
const filterPlaceholder = "Filter models...";

function formData(overrides: Partial<ProfileFormData> = {}): ProfileFormData {
  return {
    name: "Profile",
    model: "mock-fast",
    mode: "",
    cli_passthrough: false,
    cli_flags: [],
    command_prefix: "",
    ...overrides,
  } as ProfileFormData;
}

const models: ModelEntry[] = [
  { id: "mock-fast", name: "Mock Fast" },
  { id: "mock-smart", name: "Mock Smart" },
];

function renderPicker(
  profile: ProfileFormData,
  discovery?: ModelDiscovery,
  onChange: (patch: Partial<ProfileFormData>) => void = vi.fn(),
  disabled?: boolean,
) {
  return render(
    <TooltipProvider>
      <ModelPicker
        profile={profile}
        models={models}
        currentModelId={undefined}
        configOptions={[]}
        onChange={onChange}
        ariaLabel={startModelAria}
        goneModelLabel={goneLabel}
        disabled={disabled}
        discovery={discovery}
      />
    </TooltipProvider>,
  );
}

const cliDiscovery: ModelDiscovery = {
  source: "cli_command",
  executable: "codex",
  cli_version: "0.155.1",
  status: "ok",
  allows_custom_model: true,
};

// @covers AC-AGENTS-COPILOT-FUSION-001.2
it("selects a discovered Fusion tier without sending a synthetic model ID", async () => {
  const context = { flag: "--context long_context", enabled: true, description: "" };
  const change = vi.fn();
  function Form() {
    const [profile, setProfile] = useState(
      formData({
        config_options: { reasoning_effort: "max", other: "keep" },
        cli_flags: [context],
      }),
    );
    const onChange = (patch: Partial<ProfileFormData>) => {
      change(patch);
      setProfile((current) => ({ ...current, ...patch }));
    };
    const fusion = useCopilotFusionPicker(profile, ["standard", "future-tier"], onChange);
    return (
      <ModelPicker
        profile={profile}
        models={[...models, { id: "auto", name: "Auto" }]}
        currentModelId={undefined}
        configOptions={[]}
        ariaLabel={startModelAria}
        goneModelLabel={goneLabel}
        fusion={fusion}
        onChange={onChange}
      />
    );
  }
  render(
    <TooltipProvider>
      <Form />
    </TooltipProvider>,
  );
  const trigger = screen.getByRole("button", { name: startModelAria });
  fireEvent.click(trigger);
  fireEvent.click(await screen.findByText("Copilot Fusion"));
  expect(change).not.toHaveBeenCalled();
  fireEvent.click(await screen.findByRole("radio", { name: /future-tier/i }));
  expect(change).toHaveBeenCalledWith({
    model: "auto",
    config_options: { other: "keep" },
    cli_flags: [
      context,
      expect.objectContaining({
        flag: "--model fusion --fusion-tier future-tier --reasoning-effort none",
        enabled: true,
      }),
    ],
  });
  expect(trigger.textContent).toMatch(/Copilot Fusion.*future-tier/i);
  fireEvent.click(await screen.findByRole("option", { name: "Auto" }));
  expect(change).toHaveBeenLastCalledWith({ model: "auto", cli_flags: [context] });
});

describe("ModelPicker without discovery (non-host-CLI agent)", () => {
  it("keeps a gone saved model disabled with its reason, as before", () => {
    renderPicker(formData({ model: "claude-gone" }));

    const trigger = screen.getByRole("button", { name: startModelAria });
    expect(trigger.className).toContain("text-destructive");

    fireEvent.click(trigger);
    const option = screen.getByRole("option", { name: /claude-gone/i });
    expect(option.getAttribute("aria-disabled")).toBe("true");
  });

  // @covers AC-AGENTS-COPILOT-PLUGINS-006.8
  it("does not mark a saved model unavailable while discovery is blocked", () => {
    renderPicker(formData({ model: "claude-gone" }), undefined, vi.fn(), true);

    const trigger = screen.getByRole("button", { name: startModelAria });
    expect(trigger.textContent).toContain("claude-gone");
    expect(trigger.className).not.toContain("text-destructive");
  });

  it("renders no discovery note", () => {
    renderPicker(formData());
    expect(screen.queryByTestId(discoveryNoteTestId)).toBeNull();
  });
});

describe("ModelPicker with host CLI discovery", () => {
  it("shows a saved model absent from the list as a selectable custom entry", () => {
    const onChange = vi.fn();
    renderPicker(formData({ model: customModelId }), cliDiscovery, onChange);

    const trigger = screen.getByRole("button", { name: startModelAria });
    expect(trigger.className).not.toContain("text-destructive");

    fireEvent.click(trigger);
    const option = screen.getByRole("option", { name: /claude-opus-5-5/i });
    expect(option.getAttribute("aria-disabled")).not.toBe("true");

    fireEvent.click(option);
    expect(onChange).toHaveBeenCalledWith({ model: customModelId });
  });

  it("renders the discovery note with the CLI source and version", () => {
    render(<ModelDiscoveryNote discovery={cliDiscovery} />);
    expect(screen.getByTestId(discoveryNoteTestId).textContent).toBe("Models from codex 0.155.1");
  });

  it("renders the no-listing note when the CLI publishes no model list", () => {
    render(
      <ModelDiscoveryNote
        discovery={{
          source: "acp_probe",
          executable: "claude",
          status: "skipped",
          allows_custom_model: true,
        }}
      />,
    );
    expect(screen.getByTestId(discoveryNoteTestId).textContent).toBe(
      "claude does not publish a model list. Type a model ID to use another model.",
    );
  });

  it("localizes the failure note for a known discovery status", () => {
    render(
      <ModelDiscoveryNote
        discovery={{
          source: "acp_probe",
          executable: "codex",
          status: "not_logged_in",
          error: "raw vendor login diagnostic",
          allows_custom_model: true,
        }}
      />,
    );
    expect(screen.getByTestId(discoveryNoteTestId).textContent).toBe(
      "Model discovery failed: The command-line tool is not signed in.",
    );
  });

  it("offers a custom row for typed text with no exact match and selects it verbatim", () => {
    const onChange = vi.fn();
    renderPicker(formData(), cliDiscovery, onChange);

    fireEvent.click(screen.getByRole("button", { name: startModelAria }));
    fireEvent.change(screen.getByPlaceholderText(filterPlaceholder), {
      target: { value: customModelId },
    });

    const customRow = screen.getByTestId("model-config-custom-row");
    expect(customRow.textContent).toContain(`Use "${customModelId}" as model ID`);

    fireEvent.click(customRow);
    expect(onChange).toHaveBeenCalledWith({ model: customModelId });
  });

  it("does not offer the custom row once the typed text exactly matches a listed model", () => {
    renderPicker(formData(), cliDiscovery);

    fireEvent.click(screen.getByRole("button", { name: startModelAria }));
    fireEvent.change(screen.getByPlaceholderText(filterPlaceholder), {
      target: { value: "mock-fast" },
    });

    expect(screen.queryByTestId("model-config-custom-row")).toBeNull();
  });
});

it("keeps CLI models selectable alongside ACP model config options", () => {
  const onChange = vi.fn();
  render(
    <TooltipProvider>
      <ModelPicker
        profile={formData()}
        models={[...models, { id: "new-cli-model", name: "New CLI model", source: "cli" }]}
        currentModelId="mock-fast"
        configOptions={[
          {
            id: "model",
            type: "select",
            name: "Model",
            category: "model",
            currentValue: "mock-fast",
            options: [{ value: "mock-fast", name: "Mock Fast" }],
          },
        ]}
        onChange={onChange}
        ariaLabel={startModelAria}
        goneModelLabel={goneLabel}
        discovery={cliDiscovery}
      />
    </TooltipProvider>,
  );
  fireEvent.click(screen.getByRole("button", { name: startModelAria }));
  const cliRow = screen.getByRole("option", { name: "New CLI model" });
  expect(cliRow.textContent).toContain("Host CLI");
  fireEvent.click(cliRow);
  expect(onChange).toHaveBeenCalledWith({ model: "new-cli-model" });
});

// @covers AC-AGENTS-GROK-002.2
it("shows no model when a choice is required and none was made", () => {
  render(
    <TooltipProvider>
      <ModelPicker
        profile={formData({ model: "" })}
        models={models}
        currentModelId="mock-fast"
        configOptions={[
          {
            type: "select",
            id: "model",
            name: "Model",
            category: "model",
            currentValue: "mock-fast",
            options: models.map((model) => ({ value: model.id, name: model.name })),
          },
        ]}
        onChange={vi.fn()}
        ariaLabel={startModelAria}
        goneModelLabel={goneLabel}
        requireModelChoice
      />
    </TooltipProvider>,
  );

  expect(screen.getByRole("button", { name: startModelAria }).textContent).not.toContain(
    "Mock Fast",
  );
});
