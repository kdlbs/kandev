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
  it("keeps labelled text and number inputs controlled", () => {
    const onTextChange = vi.fn();
    const onNumberChange = vi.fn();
    render(
      <>
        <Input label="Title" value="Draft" onValueChange={onTextChange} />
        <Input label="Count" type="number" value="2" onValueChange={onNumberChange} />
      </>,
    );

    fireEvent.change(screen.getByRole("textbox", { name: "Title" }), {
      target: { value: "Updated" },
    });
    fireEvent.change(screen.getByLabelText("Count"), { target: { value: "3" } });

    expect(onTextChange).toHaveBeenCalledWith("Updated");
    expect(onNumberChange).toHaveBeenCalledWith("3");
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
