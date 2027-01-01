import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem } from "@kandev/ui/dropdown-menu";

afterEach(cleanup);

function openMenu(onSelect: () => void) {
  render(
    <DropdownMenu open modal={false}>
      <DropdownMenuContent>
        <DropdownMenuItem onSelect={onSelect}>Start fresh</DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>,
  );
  return screen.getByRole("menuitem");
}

describe("DropdownMenuContent", () => {
  // A phone sheet appears under the finger that opened it.
  it("ignores a pointer click whose press started outside the menu", () => {
    const onSelect = vi.fn();
    fireEvent.click(openMenu(onSelect), { detail: 1 });
    expect(onSelect).not.toHaveBeenCalled();
  });

  it("selects on a press inside the menu and on keyboard activation", () => {
    const onSelect = vi.fn();
    const item = openMenu(onSelect);
    fireEvent.click(item, { detail: 0 });
    fireEvent.pointerDown(item);
    fireEvent.click(item, { detail: 1 });
    expect(onSelect).toHaveBeenCalledTimes(2);
  });

  it.each(["click", "pointerCancel"] as const)(
    "does not carry an inside press past a %s",
    (end) => {
      const onSelect = vi.fn();
      const item = openMenu(onSelect);
      fireEvent.pointerDown(item);
      if (end === "click") fireEvent.click(item, { detail: 1 });
      else fireEvent.pointerCancel(item);
      onSelect.mockClear();
      fireEvent.click(item, { detail: 1 });
      expect(onSelect).not.toHaveBeenCalled();
    },
  );
});
