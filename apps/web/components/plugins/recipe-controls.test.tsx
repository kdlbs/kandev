import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import {
  Checkbox,
  ConfirmButton,
  Badge,
  Button,
  EmptyState,
  Form,
  Input,
  ListItem,
  Progress,
  Select,
  Stack,
  Switch,
  Textarea,
} from "./recipe-controls";

const useTouchTargetsMock = vi.hoisted(() => vi.fn(() => false));

vi.mock("./use-touch-targets", () => ({
  useTouchTargets: useTouchTargetsMock,
}));

afterEach(() => {
  cleanup();
  useTouchTargetsMock.mockReturnValue(false);
});

describe("recipe controls", () => {
  it("keeps labelled text, number, and date inputs controlled", () => {
    const onTextChange = vi.fn();
    const onNumberChange = vi.fn();
    const onDateChange = vi.fn();
    render(
      <>
        <Input label="Title" value="Draft" onValueChange={onTextChange} />
        <Input label="Count" type="number" value="2" onValueChange={onNumberChange} />
        <Input label="Due date" type="date" value="2027-03-15" onValueChange={onDateChange} />
      </>,
    );

    fireEvent.change(screen.getByRole("textbox", { name: "Title" }), {
      target: { value: "Updated" },
    });
    fireEvent.change(screen.getByLabelText("Count"), { target: { value: "3" } });
    const dateInput = screen.getByLabelText("Due date") as HTMLInputElement;
    expect(dateInput.type).toBe("date");
    expect(dateInput.className).toContain("dark:[color-scheme:dark]");
    expect(dateInput.parentElement?.className).toContain("min-w-36");
    fireEvent.change(dateInput, { target: { value: "2027-04-01" } });

    expect(onTextChange).toHaveBeenCalledWith("Updated");
    expect(onNumberChange).toHaveBeenCalledWith("3");
    expect(onDateChange).toHaveBeenCalledWith("2027-04-01");
  });

  it("keeps labelled multi-line input controlled", () => {
    const onValueChange = vi.fn();
    render(<Textarea label="Prompt" value="First" onValueChange={onValueChange} />);

    fireEvent.change(screen.getByRole("textbox", { name: "Prompt" }), {
      target: { value: "Second" },
    });

    expect(onValueChange).toHaveBeenCalledWith("Second");
  });

  it("wires checkbox and select changes to their named values", () => {
    const onCheckedChange = vi.fn();
    const onValueChange = vi.fn();
    render(
      <>
        <Checkbox label="Done" checked={false} onCheckedChange={onCheckedChange} />
        <Select
          label="Priority"
          value="normal"
          onValueChange={onValueChange}
          options={[
            { value: "normal", label: "Normal" },
            { value: "urgent", label: "Urgent" },
          ]}
        />
      </>,
    );

    fireEvent.click(screen.getByRole("checkbox", { name: "Done" }));
    fireEvent.click(screen.getByRole("combobox", { name: "Priority" }));
    fireEvent.click(screen.getByRole("option", { name: "Urgent" }));

    expect(onCheckedChange).toHaveBeenCalledWith(true);
    expect(onValueChange).toHaveBeenCalledWith("urgent");
  });

  it("submits the form without a page navigation", () => {
    const onSubmit = vi.fn();
    const { container } = render(
      <Form onSubmit={onSubmit}>
        <Input label="Title" value="Draft" onValueChange={vi.fn()} />
        <button type="submit">Save</button>
      </Form>,
    );

    fireEvent.submit(container.querySelector("form")!);

    expect(onSubmit).toHaveBeenCalledTimes(1);
    expect(container.querySelector("form")?.getAttribute(LAYOUT_ATTR)).toBe("inline");
    expect(container.querySelector("form")?.className).toContain("flex-row");
    expect(container.querySelector("form")?.className).toContain("flex-wrap");
  });
});

const LAYOUT_ATTR = "data-layout";
const VARIANT_ATTR = "data-variant";
const SHOW_ARCHIVED_LABEL = "Show archived";

describe("recipe form layout", () => {
  it("stacks multi-field forms full width with the submit button below", () => {
    const { container } = render(
      <Form onSubmit={vi.fn()}>
        <Input label="What" value="" onValueChange={vi.fn()} />
        <Input label="Amount" type="number" value="" onValueChange={vi.fn()} />
        <Select
          label="Category"
          value="Food"
          onValueChange={vi.fn()}
          options={[{ value: "Food", label: "Food" }]}
        />
        <Button type="submit">Add expense</Button>
      </Form>,
    );

    const form = container.querySelector("form")!;
    expect(form.getAttribute(LAYOUT_ATTR)).toBe("stacked");
    expect(form.className).toContain("flex-col");
    expect(form.className).not.toContain("items-start");
    expect(form.className).toContain("[&>button]:self-start");
    expect(screen.getByLabelText("What").parentElement?.className).toContain("w-full");
    expect(screen.getByLabelText("What").parentElement?.className).not.toContain("flex-1");
    expect(screen.getByLabelText("Amount").parentElement?.className).toContain("w-full");
    expect(screen.getByRole("combobox", { name: "Category" }).parentElement?.className).toContain(
      "w-full",
    );
    expect(screen.getByRole("button", { name: "Add expense" }).className).not.toContain("w-full");
  });

  it("stacks a form containing a single textarea", () => {
    const { container } = render(
      <Form onSubmit={vi.fn()}>
        <Textarea label="Why" value="" onValueChange={vi.fn()} />
        <Button type="submit">Save note</Button>
      </Form>,
    );

    const form = container.querySelector("form")!;
    expect(form.getAttribute(LAYOUT_ATTR)).toBe("stacked");
    expect(form.className).toContain("flex-col");
    expect(screen.getByLabelText("Why").parentElement?.className).toContain("w-full");
  });

  it("stacks forms when multiple fields are nested inside wrappers", () => {
    const { container } = render(
      <Form onSubmit={vi.fn()}>
        <Stack>
          <Input label="First" value="" onValueChange={vi.fn()} />
          <Input label="Second" value="" onValueChange={vi.fn()} />
        </Stack>
        <Button type="submit">Save</Button>
      </Form>,
    );

    const form = container.querySelector("form")!;
    expect(form.getAttribute(LAYOUT_ATTR)).toBe("stacked");
    expect(form.className).toContain("flex-col");
    expect(screen.getByLabelText("First").parentElement?.className).toContain("w-full");
    expect(screen.getByLabelText("Second").parentElement?.className).toContain("w-full");
    expect(screen.getByRole("button", { name: "Save" }).className).not.toContain("w-full");
  });

  it("stacks forms when a textarea is nested inside a wrapper", () => {
    const { container } = render(
      <Form onSubmit={vi.fn()}>
        <div>
          <Textarea label="Notes" value="" onValueChange={vi.fn()} />
        </div>
        <Button type="submit">Save</Button>
      </Form>,
    );

    const form = container.querySelector("form")!;
    expect(form.getAttribute(LAYOUT_ATTR)).toBe("stacked");
    expect(form.className).toContain("flex-col");
    expect(form.className).not.toContain("items-start");
    expect(screen.getByLabelText("Notes").parentElement?.className).toContain("w-full");
  });
});

describe("inline recipe form layout", () => {
  it("expands a single inline select to fill available width", () => {
    const { container } = render(
      <Form onSubmit={vi.fn()}>
        <Select
          label="Priority"
          value="normal"
          onValueChange={vi.fn()}
          options={[
            { value: "normal", label: "Normal" },
            { value: "urgent", label: "Urgent" },
          ]}
        />
        <Button type="submit">Save</Button>
      </Form>,
    );

    const form = container.querySelector("form")!;
    expect(form.getAttribute(LAYOUT_ATTR)).toBe("inline");
    expect(form.className).toContain("flex-row");
    const wrapperClass = screen.getByRole("combobox", { name: "Priority" }).parentElement
      ?.className;
    expect(wrapperClass).toContain("flex-1");
    expect(wrapperClass).toContain("min-w-32");
    expect(wrapperClass).not.toContain("w-full");
  });

  it("expands and vertically centers a single inline checkbox", () => {
    const { container } = render(
      <Form onSubmit={vi.fn()}>
        <Checkbox label="Enable notifications" checked={false} onCheckedChange={vi.fn()} />
        <Button type="submit">Save</Button>
      </Form>,
    );

    const form = container.querySelector("form")!;
    expect(form.getAttribute(LAYOUT_ATTR)).toBe("inline");
    expect(form.className).toContain("flex-row");
    const wrapperClass = screen.getByRole("checkbox", { name: "Enable notifications" })
      .parentElement?.className;
    expect(wrapperClass).toContain("flex-1");
    expect(wrapperClass).toContain("self-center");
    expect(wrapperClass).not.toContain("w-full");
  });

  it("keeps standalone checkbox and select unstretched outside a form", () => {
    render(
      <Stack>
        <Checkbox label="Habit done" checked={false} onCheckedChange={vi.fn()} />
        <Select
          label="Filter"
          value="all"
          onValueChange={vi.fn()}
          options={[{ value: "all", label: "All" }]}
        />
      </Stack>,
    );

    const checkboxClass = screen.getByRole("checkbox", { name: "Habit done" }).parentElement
      ?.className;
    expect(checkboxClass).not.toContain("self-center");
    expect(checkboxClass).not.toContain("flex-1");
    expect(checkboxClass).not.toContain("w-full");

    const selectClass = screen.getByRole("combobox", { name: "Filter" }).parentElement?.className;
    expect(selectClass).not.toContain("flex-1");
    expect(selectClass).not.toContain("w-full");
  });
});

describe("recipe control defaults", () => {
  it("shows accessible progress and empty states and compact list layout", () => {
    render(
      <>
        <Progress label="Complete" value={3} max={5} />
        <Progress label="1 of 2 done" value={1} max={2} />
        <EmptyState title="Nothing here" description="Add an item to begin." />
        <Stack>
          <ListItem>First item</ListItem>
          <ListItem>Second item</ListItem>
        </Stack>
      </>,
    );

    expect(
      screen.getByRole("progressbar", { name: "Complete" }).getAttribute("aria-valuenow"),
    ).toBe("3");
    expect(
      screen.getByRole("progressbar", { name: "Complete" }).getAttribute("aria-valuemax"),
    ).toBe("5");
    expect(screen.getByText("Nothing here")).toBeTruthy();
    expect(screen.getAllByRole("listitem")).toHaveLength(2);
    expect(screen.getByRole("list").className).toContain("min-w-0");
    expect(
      screen.getByRole("progressbar", { name: "1 of 2 done" }).getAttribute("aria-valuenow"),
    ).toBe("1");
    expect(
      screen.getByRole("progressbar", { name: "1 of 2 done" }).getAttribute("aria-valuemax"),
    ).toBe("2");
    expect(
      screen
        .getByRole("progressbar", { name: "1 of 2 done" })
        .querySelector('[data-slot="progress-indicator"]')
        ?.getAttribute("style"),
    ).toContain("translateX(-50%)");
  });

  it("defaults count badges and ListItem buttons to quiet variants", () => {
    render(
      <ListItem>
        <Button>Remove</Button>
        <Badge>2</Badge>
      </ListItem>,
    );

    expect(screen.getByRole("button", { name: "Remove" }).getAttribute(VARIANT_ATTR)).toBe("ghost");
    expect(screen.getByText("2").getAttribute(VARIANT_ATTR)).toBe("secondary");
  });
});

describe("Switch control", () => {
  it("toggles controlled state by switch or label and respects disabled", () => {
    const onCheckedChange = vi.fn();
    const { rerender } = render(
      <Switch label={SHOW_ARCHIVED_LABEL} checked={false} onCheckedChange={onCheckedChange} />,
    );

    const toggle = screen.getByRole("switch", { name: SHOW_ARCHIVED_LABEL });
    expect(toggle.getAttribute("aria-checked")).toBe("false");
    fireEvent.click(toggle);
    expect(onCheckedChange).toHaveBeenCalledWith(true);

    rerender(
      <Switch label={SHOW_ARCHIVED_LABEL} checked={true} onCheckedChange={onCheckedChange} />,
    );
    expect(
      screen.getByRole("switch", { name: SHOW_ARCHIVED_LABEL }).getAttribute("aria-checked"),
    ).toBe("true");
    fireEvent.click(screen.getByText(SHOW_ARCHIVED_LABEL));
    expect(onCheckedChange).toHaveBeenCalledWith(false);

    onCheckedChange.mockClear();
    rerender(
      <Switch
        label={SHOW_ARCHIVED_LABEL}
        checked={true}
        disabled
        onCheckedChange={onCheckedChange}
      />,
    );
    const disabledToggle = screen.getByRole("switch", { name: SHOW_ARCHIVED_LABEL });
    expect(disabledToggle.hasAttribute("disabled")).toBe(true);
    fireEvent.click(disabledToggle);
    expect(onCheckedChange).not.toHaveBeenCalled();
  });

  it("stacks multi-field forms containing a switch and expands a single inline switch", () => {
    const { container, rerender } = render(
      <Form onSubmit={vi.fn()}>
        <Switch label="Reminders" checked={false} onCheckedChange={vi.fn()} />
        <Input label="Note" value="" onValueChange={vi.fn()} />
        <Button type="submit">Save</Button>
      </Form>,
    );

    expect(container.querySelector("form")?.getAttribute(LAYOUT_ATTR)).toBe("stacked");
    expect(screen.getByRole("switch", { name: "Reminders" }).parentElement?.className).toContain(
      "w-full",
    );

    rerender(
      <Form onSubmit={vi.fn()}>
        <Switch label="Reminders" checked={false} onCheckedChange={vi.fn()} />
        <Button type="submit">Save</Button>
      </Form>,
    );

    expect(container.querySelector("form")?.getAttribute(LAYOUT_ATTR)).toBe("inline");
    const wrapperClass = screen.getByRole("switch", { name: "Reminders" }).parentElement?.className;
    expect(wrapperClass).toContain("flex-1");
    expect(wrapperClass).toContain("self-center");
  });

  it("applies 44px touch target classes on phone", () => {
    useTouchTargetsMock.mockReturnValue(true);
    render(<Switch label="Compact mode" checked={false} onCheckedChange={vi.fn()} />);

    const toggle = screen.getByRole("switch", { name: "Compact mode" });
    expect(toggle.parentElement?.className).toContain("min-h-11");
    expect(screen.getByText("Compact mode").className).toContain("min-h-11");
  });
});

describe("ConfirmButton control", () => {
  it("opens a dialog and only calls onConfirm when confirmed", () => {
    const onConfirm = vi.fn();
    render(
      <ConfirmButton
        label="Clear completed"
        title="Clear completed items?"
        description="This removes every completed item."
        confirmLabel="Clear all"
        onConfirm={onConfirm}
      />,
    );

    const trigger = screen.getByRole("button", { name: "Clear completed" });
    expect(trigger.getAttribute(VARIANT_ATTR)).toBe("destructive");
    expect(screen.queryByRole("alertdialog")).toBeNull();

    fireEvent.click(trigger);
    expect(screen.getByRole("alertdialog")).toBeTruthy();
    expect(screen.getByText("Clear completed items?")).toBeTruthy();
    expect(screen.getByText("This removes every completed item.")).toBeTruthy();
    expect(onConfirm).not.toHaveBeenCalled();

    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    expect(screen.queryByRole("alertdialog")).toBeNull();
    expect(onConfirm).not.toHaveBeenCalled();

    fireEvent.click(trigger);
    fireEvent.click(screen.getByRole("button", { name: "Clear all" }));
    expect(onConfirm).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole("alertdialog")).toBeNull();
  });

  it("uses translated default confirm label and supports non-destructive variants and disabled state", () => {
    const onConfirm = vi.fn();
    const { rerender } = render(
      <ConfirmButton
        label="Archive"
        title="Archive this list?"
        variant="outline"
        onConfirm={onConfirm}
      />,
    );

    const trigger = screen.getByRole("button", { name: "Archive" });
    expect(trigger.getAttribute(VARIANT_ATTR)).toBe("outline");
    fireEvent.click(trigger);
    expect(screen.getByRole("button", { name: "Confirm" })).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));

    rerender(
      <ConfirmButton label="Archive" title="Archive this list?" disabled onConfirm={onConfirm} />,
    );
    const disabledTrigger = screen.getByRole("button", { name: "Archive" });
    expect(disabledTrigger.hasAttribute("disabled")).toBe(true);
    fireEvent.click(disabledTrigger);
    expect(screen.queryByRole("alertdialog")).toBeNull();
    expect(onConfirm).not.toHaveBeenCalled();
  });

  it("applies 44px touch targets on trigger and dialog actions on phone", () => {
    useTouchTargetsMock.mockReturnValue(true);
    render(
      <ConfirmButton
        label="Reset month"
        title="Reset month?"
        confirmLabel="Reset"
        onConfirm={vi.fn()}
      />,
    );

    const trigger = screen.getByRole("button", { name: "Reset month" });
    expect(trigger.className).toContain("min-h-11");

    fireEvent.click(trigger);
    expect(screen.getByRole("button", { name: "Cancel" }).className).toContain("min-h-11");
    expect(screen.getByRole("button", { name: "Reset" }).className).toContain("min-h-11");
  });
});
