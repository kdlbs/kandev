import { TooltipProvider } from "@kandev/ui/tooltip";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { useDockviewStore } from "@/lib/state/dockview-store";
import { TodoIndicator, type TodoDisplayItem } from "./todo-indicator";

const TRIGGER = "todo-indicator";
const CONTENT = "todo-indicator-popover";

const todos = [
  { text: "Write tests", status: "completed" as const },
  { text: "Implement feature", status: "in_progress" as const },
];

function viewport(width: number, fine: boolean) {
  Object.defineProperty(window, "innerWidth", { configurable: true, value: width });
  vi.stubGlobal("matchMedia", (query: string) => ({
    matches: query === "(pointer: fine)" && fine,
    media: query,
    addEventListener: () => {},
    removeEventListener: () => {},
  }));
}

function renderChip(items: TodoDisplayItem[] = todos, canOpenPanel = false) {
  render(
    <TooltipProvider>
      <TodoIndicator todos={items} canOpenPanel={canOpenPanel} />
    </TooltipProvider>,
  );
}

function tap(trigger: HTMLElement) {
  fireEvent.pointerEnter(trigger, { pointerType: "touch" });
  fireEvent.pointerDown(trigger, { pointerType: "touch", button: 0 });
  fireEvent.touchStart(trigger);
  fireEvent.pointerUp(trigger, { pointerType: "touch", button: 0 });
  fireEvent.touchEnd(trigger);
  fireEvent.click(trigger);
}

function expectChecklist() {
  const details = screen.getByTestId(CONTENT);
  expect(within(details).getByText("Write tests")).toBeTruthy();
  expect(within(details).getByText("Implement feature")).toBeTruthy();
  expect(details.textContent).toContain("1/2");
  expect(within(details).getByText("Write tests").className).toContain("line-through");
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  useDockviewStore.setState({ api: null });
});

describe("TodoIndicator disclosure", () => {
  it.each([
    ["wide coarse pointer", 1280],
    ["phone", 390],
  ])("opens a dismissible drawer from a %s tap", async (_name, width) => {
    viewport(width, false);
    renderChip();
    tap(screen.getByTestId(TRIGGER));
    const drawer = await screen.findByTestId("todo-indicator-drawer");
    expectChecklist();
    expect(within(drawer).queryByRole("button", { name: /Todos panel/ })).toBeNull();
    fireEvent.click(within(drawer).getByRole("button", { name: "Close" }));
    await waitFor(() =>
      expect(screen.getByTestId(TRIGGER).getAttribute("aria-expanded")).toBe("false"),
    );
  });

  it("toggles on fine pointers and previews only the current item on focus", async () => {
    viewport(1280, true);
    renderChip();
    const trigger = screen.getByTestId(TRIGGER);
    fireEvent.focus(trigger);
    expect((await screen.findByRole("tooltip")).textContent).toBe("Implement feature");
    expect(screen.queryByTestId(CONTENT)).toBeNull();

    fireEvent.click(trigger);
    await screen.findByTestId(CONTENT);
    expectChecklist();
    expect(trigger.getAttribute("aria-expanded")).toBe("true");
    expect(screen.queryByRole("tooltip")).toBeNull();

    fireEvent.click(trigger);
    await waitFor(() => expect(screen.queryByTestId(CONTENT)).toBeNull());
  });

  it("opens the Todos panel when the workbench is available", async () => {
    viewport(1280, true);
    const addTodosPanel = vi.fn();
    useDockviewStore.setState({ api: {} as never, addTodosPanel });
    renderChip(todos, true);
    fireEvent.click(screen.getByTestId(TRIGGER));
    fireEvent.click(await screen.findByRole("button", { name: "Open Todos panel" }));
    expect(addTodosPanel).toHaveBeenCalledOnce();
    await waitFor(() => expect(screen.queryByTestId(CONTENT)).toBeNull());
  });
});

describe("TodoIndicator panel action and labels", () => {
  it("offers no panel action when the Todos panel would not stay open", async () => {
    viewport(1280, true);
    useDockviewStore.setState({ api: {} as never });
    renderChip();
    fireEvent.click(screen.getByTestId(TRIGGER));
    await screen.findByTestId(CONTENT);
    expect(screen.queryByRole("button", { name: "Open Todos panel" })).toBeNull();
  });

  it("uses the singular label for one item", () => {
    viewport(1280, true);
    renderChip([{ text: "Only", status: "pending" }]);
    expect(screen.getByTestId(TRIGGER).textContent).toBe("0/1 todo");
  });
});

describe("TodoIndicator progress", () => {
  it("names the count and excludes cancelled items", () => {
    viewport(1280, true);
    renderChip([...todos, { text: "Dropped", status: "cancelled" }]);
    const trigger = screen.getByTestId(TRIGGER);
    expect(trigger.textContent).toBe("1/2 todos");
    expect(trigger.getAttribute("aria-label")).toBe("1/2 todos completed");
  });

  it.each([
    ["no items", []],
    ["only cancelled items", [{ text: "Dropped", status: "cancelled" as const }]],
  ])("renders no chip with %s", (_name, items) => {
    viewport(1280, false);
    renderChip(items);
    expect(screen.queryByTestId(TRIGGER)).toBeNull();
  });
});
