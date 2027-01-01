import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { afterEach, describe, expect, it, vi } from "vitest";

import { Combobox, type ComboboxOption } from "@/components/combobox";

afterEach(() => cleanup());

const options: ComboboxOption[] = [
  { value: "first", label: "First" },
  { value: "current", label: "Current" },
  { value: "last", label: "Last" },
];
const selectedAttribute = "data-selected";
const AGENT_COMBOBOX_LABEL = "Choose an agent";

describe("Combobox", () => {
  it("associates field help text with the trigger control", () => {
    render(
      <Combobox
        options={options}
        value="current"
        onValueChange={vi.fn()}
        ariaLabel={AGENT_COMBOBOX_LABEL}
        ariaDescribedBy="agent-help"
      />,
    );

    expect(
      screen.getByRole("combobox", { name: AGENT_COMBOBOX_LABEL }).getAttribute("aria-describedby"),
    ).toBe("agent-help");
  });

  it("puts the current option first with a persistent selected surface", () => {
    render(
      <Combobox
        options={options}
        value="current"
        onValueChange={vi.fn()}
        ariaLabel={AGENT_COMBOBOX_LABEL}
        dropdownLabel="Agents"
      />,
    );

    fireEvent.click(screen.getByRole("combobox", { name: AGENT_COMBOBOX_LABEL }));

    const renderedOptions = screen.getAllByRole("option");
    expect(renderedOptions.map((option) => option.textContent?.trim())).toEqual([
      "Current",
      "First",
      "Last",
    ]);
    expect(renderedOptions[0].className).toContain("bg-card");
    expect(renderedOptions[0].className).toContain("border-primary/50");

    const searchInput = document.querySelector("[cmdk-input]");
    expect(searchInput).not.toBeNull();
    expect(renderedOptions[0].getAttribute(selectedAttribute)).toBe("true");

    fireEvent.keyDown(searchInput!, { key: "ArrowDown" });
    expect(renderedOptions[0].getAttribute(selectedAttribute)).toBe("false");
    expect(renderedOptions[1].getAttribute(selectedAttribute)).toBe("true");

    fireEvent.keyDown(searchInput!, { key: "ArrowUp" });
    expect(renderedOptions[0].getAttribute(selectedAttribute)).toBe("true");
  });

  it("keeps a disabled current option first and non-selectable", () => {
    render(
      <TooltipProvider>
        <Combobox
          options={[
            { value: "available", label: "Available" },
            {
              value: "current",
              label: "Unavailable current",
              disabled: true,
              disabledReason: "No longer available",
            },
          ]}
          value="current"
          onValueChange={vi.fn()}
          ariaLabel={AGENT_COMBOBOX_LABEL}
        />
      </TooltipProvider>,
    );

    fireEvent.click(screen.getByRole("combobox", { name: AGENT_COMBOBOX_LABEL }));

    const renderedOptions = screen.getAllByRole("option");
    expect(renderedOptions.map((option) => option.textContent?.trim())).toEqual([
      "Unavailable current",
      "Available",
    ]);
    expect(renderedOptions[0].getAttribute("aria-disabled")).toBe("true");
    expect(renderedOptions[0].className).toContain("bg-card");
  });
});

describe("Combobox groups", () => {
  it("keeps grouped sections in their declared order when the selected option is in a later group", () => {
    render(
      <Combobox
        options={[
          { value: "used", label: "Alpha agent", group: "Used in your workflows" },
          { value: "other", label: "Beta agent", group: "Other agents" },
        ]}
        value="other"
        onValueChange={vi.fn()}
        ariaLabel={AGENT_COMBOBOX_LABEL}
      />,
    );

    fireEvent.click(screen.getByRole("combobox", { name: AGENT_COMBOBOX_LABEL }));
    const expectGroupOrder = () =>
      expect(
        Array.from(document.querySelectorAll("[cmdk-group-heading]")).map((heading) =>
          heading.textContent?.trim(),
        ),
      ).toEqual(["Used in your workflows", "Other agents"]);
    expectGroupOrder();

    fireEvent.change(document.querySelector("[cmdk-input]")!, { target: { value: "agent" } });
    expectGroupOrder();
  });
});

describe("Combobox selection", () => {
  it("notifies open-state listeners when an option selection closes the menu", () => {
    const onOpenChange = vi.fn();
    const onValueChange = vi.fn();
    render(
      <Combobox
        options={options}
        value=""
        onValueChange={onValueChange}
        onOpenChange={onOpenChange}
        ariaLabel={AGENT_COMBOBOX_LABEL}
      />,
    );

    fireEvent.click(screen.getByRole("combobox", { name: AGENT_COMBOBOX_LABEL }));
    expect(onOpenChange).toHaveBeenLastCalledWith(true);
    fireEvent.click(screen.getByRole("option", { name: "First" }));

    expect(onValueChange).toHaveBeenCalledWith("first");
    expect(onOpenChange).toHaveBeenLastCalledWith(false);
  });
});

describe("Combobox trigger indicators", () => {
  it("shows the loading spinner even when the chevron is hidden", () => {
    const view = (loading: boolean) => (
      <Combobox
        options={options}
        value="current"
        onValueChange={vi.fn()}
        ariaLabel={AGENT_COMBOBOX_LABEL}
        showChevron={false}
        loading={loading}
      />
    );
    const { rerender } = render(view(true));
    const trigger = screen.getByRole("combobox", { name: AGENT_COMBOBOX_LABEL });

    expect(trigger.querySelector(".animate-spin")).not.toBeNull();
    expect(trigger.textContent).toBe("");

    rerender(view(false));
    expect(trigger.querySelector(".animate-spin")).toBeNull();
    expect(trigger.querySelector("svg")).toBeNull();
    expect(trigger.textContent).toContain("Current");
  });
});
