import { act, renderHook } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { useSessionTabDelete } from "./use-session-tab-delete";

describe("useSessionTabDelete", () => {
  it.each([
    ["handleCloseTab", true, "tab"],
    ["handleMenuDelete", true, "tab"],
    ["handleMenuDelete", false, "toast"],
  ] as const)(
    "routes %s with delete button %s to %s feedback",
    async (open, hasButton, feedback) => {
      const setConfirmDelete = vi.fn();
      const handleDelete = vi.fn().mockResolvedValue(false);
      const { result } = renderHook(() =>
        useSessionTabDelete(setConfirmDelete, handleDelete, hasButton),
      );
      act(() => result.current[open]());
      expect(setConfirmDelete).toHaveBeenCalledWith(true);
      await act(() => result.current.handleConfirmDelete());
      expect(handleDelete).toHaveBeenCalledWith({ feedback });
      expect(result.current.deleteOrigin).toBeNull();
    },
  );
});
