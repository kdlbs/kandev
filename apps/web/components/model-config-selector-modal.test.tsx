import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { Dialog, DialogContent, DialogTitle } from "@kandev/ui/dialog";
import { afterEach, describe, expect, it } from "vitest";

import { ModelConfigSelector } from "@/components/model-config-selector";

afterEach(() => {
  cleanup();
});

const modelSettingsButtonName = "Model settings";
const makeModelOptions = (count: number) =>
  Array.from({ length: count }, (_, index) => ({
    id: `model-${index + 1}`,
    name: `Model ${index + 1}`,
  }));

describe("ModelConfigSelector modal containment", () => {
  const selector = (
    <ModelConfigSelector
      modelOptions={makeModelOptions(12)}
      currentModel="model-1"
      onModelChange={() => {}}
    />
  );

  it("keeps the model list in its dialog scroll boundary after reopening", () => {
    render(
      <Dialog open>
        <DialogContent aria-describedby={undefined}>
          <DialogTitle>Quick Chat</DialogTitle>
          {selector}
        </DialogContent>
      </Dialog>,
    );
    const dialog = screen.getByRole("dialog", { name: "Quick Chat" });
    const trigger = within(dialog).getByRole("button", { name: modelSettingsButtonName });
    fireEvent.click(trigger);
    expect(dialog.contains(screen.getByRole("listbox"))).toBe(true);
    fireEvent.keyDown(screen.getByRole("combobox"), { key: "Escape" });
    fireEvent.click(trigger);
    expect(dialog.contains(screen.getByRole("listbox"))).toBe(true);
  });

  it("keeps the body portal outside a dialog", () => {
    const { container } = render(selector);
    fireEvent.click(screen.getByRole("button", { name: modelSettingsButtonName }));
    const list = screen.getByRole("listbox");
    expect(document.body.contains(list)).toBe(true);
    expect(container.contains(list)).toBe(false);
  });
});
