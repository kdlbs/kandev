import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { MAX_FILTER_SELECTIONS, MultiSelectFilterSection } from "./multi-select-filter-section";

const OPTION_A_ID = "f-option-a";
const ALL_ROW_ID = "f-all";
const ARIA_CHECKED = "aria-checked";

vi.mock("react-i18next", () => ({ useTranslation: () => ({ t: (key: string) => key }) }));
vi.mock("@kandev/ui/dropdown-menu", () => ({
  DropdownMenuLabel: ({ children }: { children: React.ReactNode }) => <div>{children}</div>,
}));

const options = [
  { id: "a", name: "Alpha" },
  { id: "b", name: "Beta" },
];

function renderSection(selectedIds: string[], handlers = { onToggle: vi.fn(), onClear: vi.fn() }) {
  render(
    <MultiSelectFilterSection
      label="Workflow"
      allLabel="All"
      testIdPrefix="f"
      options={options}
      selectedIds={selectedIds}
      {...handlers}
    />,
  );
  return handlers;
}

afterEach(cleanup);

describe("MultiSelectFilterSection", () => {
  it("checks All only while the selection is empty", () => {
    renderSection([]);
    expect(screen.getByTestId(ALL_ROW_ID).getAttribute(ARIA_CHECKED)).toBe("true");
    expect(screen.getByTestId(OPTION_A_ID).getAttribute(ARIA_CHECKED)).toBe("false");
  });

  it("toggles an option, clears through All, and marks selected rows", () => {
    const handlers = renderSection(["a"]);
    expect(screen.getByTestId(ALL_ROW_ID).getAttribute(ARIA_CHECKED)).toBe("false");
    expect(screen.getByTestId(OPTION_A_ID).getAttribute(ARIA_CHECKED)).toBe("true");
    fireEvent.click(screen.getByTestId("f-option-b"));
    expect(handlers.onToggle).toHaveBeenCalledWith("b");
    fireEvent.click(screen.getByTestId(ALL_ROW_ID));
    expect(handlers.onClear).toHaveBeenCalledTimes(1);
  });

  it("shows an unresolved selected ID as an unavailable row that can be unchecked", () => {
    const handlers = renderSection(["gone"]);
    expect(screen.getByText("common:unavailable")).toBeTruthy();
    fireEvent.click(screen.getByTestId("f-option-gone"));
    expect(handlers.onToggle).toHaveBeenCalledWith("gone");
  });

  it("disables unselected rows at the selection limit but keeps selected ones enabled", () => {
    const ids = Array.from({ length: MAX_FILTER_SELECTIONS - 1 }, (_, i) => `x${i}`).concat("a");
    renderSection(ids);
    expect(screen.getByTestId("f-option-b").hasAttribute("disabled")).toBe(true);
    expect(screen.getByTestId(OPTION_A_ID).hasAttribute("disabled")).toBe(false);
  });
});
