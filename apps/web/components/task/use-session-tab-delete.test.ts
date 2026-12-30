import { act, renderHook } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { useSessionTabDelete } from "./use-session-tab-delete";

function renderDelete(hasDeleteButton: boolean) {
  const setConfirmDelete = vi.fn();
  const handleDelete = vi.fn().mockResolvedValue(false);
  const { result } = renderHook(() =>
    useSessionTabDelete(setConfirmDelete, handleDelete, hasDeleteButton),
  );
  return { result, setConfirmDelete, handleDelete };
}

describe("useSessionTabDelete", () => {
  it.each([
    [true, "tab"],
    [false, "toast"],
  ] as const)("routes delete button %s to %s feedback", async (hasButton, feedback) => {
    const { result, handleDelete } = renderDelete(hasButton);
    await act(() => result.current.handleConfirmDelete());
    expect(handleDelete).toHaveBeenCalledWith({ feedback });
  });

  it("anchors the confirmation to the control that requested it", () => {
    const { result, setConfirmDelete } = renderDelete(true);
    const menu = document.createElement("div");
    menu.dataset.slot = "context-menu-content";
    const item = menu.appendChild(document.createElement("div"));
    item.addEventListener("select", (event) => result.current.handleMenuDelete(event));
    item.dispatchEvent(new Event("select"));
    expect(result.current.deleteAnchorRef.current).toBe(item);
    expect(result.current.deleteFocusBoundaryRef.current).toBe(menu);

    const close = document.createElement("button");
    act(() => result.current.handleCloseTab(close));
    expect(result.current.deleteAnchorRef.current).toBe(close);
    expect(result.current.deleteFocusBoundaryRef.current).toBeNull();
    expect(setConfirmDelete.mock.calls).toEqual([[true], [true]]);
  });
});
