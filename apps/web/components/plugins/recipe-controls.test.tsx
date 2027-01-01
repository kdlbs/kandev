import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import {
  Checkbox,
  Badge,
  Button,
  EmptyState,
  Form,
  Input,
  ListItem,
  Progress,
  Select,
  Stack,
  Textarea,
} from "./recipe-controls";

afterEach(cleanup);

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

    expect(screen.getByRole("button", { name: "Remove" }).getAttribute("data-variant")).toBe(
      "ghost",
    );
    expect(screen.getByText("2").getAttribute("data-variant")).toBe("secondary");
  });
});
