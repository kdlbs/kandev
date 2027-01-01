import { cleanup, render } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { ContextItem } from "@/lib/types/context";

vi.mock("./context-item-renderer", () => ({
  ContextItemRenderer: ({ item }: { item: ContextItem }) => <span>{item.label}</span>,
}));

import { ContextZone } from "./context-zone";

afterEach(cleanup);

describe("ContextZone", () => {
  it("keeps leading controls mounted while an empty row becomes visible", () => {
    const leadingContent = <button data-testid="leading-control">Add source</button>;
    const view = render(<ContextZone items={[]} leadingContent={leadingContent} hideEmptyRow />);
    const control = view.getByTestId("leading-control");

    expect(control.closest(".hidden")).not.toBeNull();

    view.rerender(
      <ContextZone
        items={[{ id: "source", kind: "prompt", label: "E2E source" }]}
        leadingContent={leadingContent}
        hideEmptyRow
      />,
    );

    expect(view.getByTestId("leading-control")).toBe(control);
    expect(control.closest(".hidden")).toBeNull();
  });
});
