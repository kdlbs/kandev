import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { afterEach, expect, it, vi } from "vitest";
import { ModelConfigSelector, type SelectConfigOption } from "./model-config-selector";

afterEach(cleanup);

const providerModelId = "gpt-5.6-sol";
const providerModelName = "GPT-5.6-Sol";
const modelSettingsButtonName = "Model settings";

it("tracks only a single categorized thinking level as options change", () => {
  const effort = {
    type: "select",
    id: "variant",
    category: "thought_level",
    name: "Thinking",
    currentValue: "med",
    options: [{ value: "med", name: "Medium" }],
  };
  const speed = {
    ...effort,
    id: "effort",
    category: undefined,
    name: "Effort",
    currentValue: "fast",
  };
  const view = (options: SelectConfigOption[]) => (
    <TooltipProvider>
      <ModelConfigSelector
        triggerSummary="chat"
        modelOptions={[{ id: providerModelId, name: providerModelName }]}
        currentModel={providerModelId}
        configOptions={options}
        onModelChange={vi.fn()}
      />
    </TooltipProvider>
  );
  const { rerender } = render(view([speed, effort]));
  const button = screen.getByRole("button", { name: modelSettingsButtonName });
  expect(button.textContent).toBe(providerModelName + " Medium");
  for (const options of [
    [speed],
    [effort, { ...effort, id: "second" }],
    [{ ...effort, currentValue: "" }],
  ]) {
    rerender(view(options));
    expect(button.textContent).toBe(providerModelName);
  }
  rerender(view([{ ...effort, currentValue: "new" }, speed]));
  expect(button.textContent).toBe(providerModelName + " new");
});

it("shortens only OpenCode display names and preserves connector identity", () => {
  const onModelChange = vi.fn();
  const modelOptions = ["First", "Second"].map((id) => ({ id, name: id + " / Custom / Large" }));
  modelOptions.push({ id: "unqualified", name: "Custom/Large" });
  const view = (agentName: string, currentModel = "First") => (
    <TooltipProvider>
      <ModelConfigSelector
        triggerSummary="chat"
        agentName={agentName}
        modelOptions={modelOptions}
        currentModel={currentModel}
        onModelChange={onModelChange}
      />
    </TooltipProvider>
  );
  const { rerender } = render(view("other"));
  const button = screen.getByRole("button", { name: modelSettingsButtonName });
  expect(button.textContent).toBe(modelOptions[0].name);
  rerender(view("opencode", "unqualified"));
  expect(button.textContent).toBe("Custom/Large");
  rerender(view("opencode", "raw / id"));
  expect(button.textContent).toBe("raw / id");
  rerender(view("opencode"));
  expect(button.textContent).toBe("Custom / Large");
  fireEvent.focus(button);
  expect(screen.getByRole("tooltip").textContent).toContain(modelOptions[0].name);
  fireEvent.click(button);
  fireEvent.click(screen.getByRole("option", { name: /Second/ }));
  expect(onModelChange).toHaveBeenCalledWith("Second");
});
