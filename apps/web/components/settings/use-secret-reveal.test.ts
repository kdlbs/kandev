import { act, renderHook } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { revealSecret } from "@/lib/api/domains/secrets-api";
import { useSecretReveal } from "./use-secret-reveal";

vi.mock("@/lib/api/domains/secrets-api", () => ({ revealSecret: vi.fn() }));
const reveal = vi.mocked(revealSecret);

describe("useSecretReveal", () => {
  beforeEach(() => reveal.mockReset());

  it("reveals with the workspace scope and hides without keeping the value", async () => {
    reveal.mockResolvedValue({ value: "s3cret" } as Awaited<ReturnType<typeof revealSecret>>);
    const { result } = renderHook(() => useSecretReveal("sec-1", "ws-1"));
    await act(() => result.current.toggle());
    expect(reveal).toHaveBeenCalledWith("sec-1", { cache: "no-store", workspaceId: "ws-1" });
    expect(result.current).toMatchObject({ value: "s3cret", revealed: true, failed: false });
    await act(() => result.current.toggle());
    expect(result.current).toMatchObject({ value: null, revealed: false });
  });

  it("records a failed reveal", async () => {
    reveal.mockRejectedValueOnce(new Error("forbidden"));
    const { result } = renderHook(() => useSecretReveal("sec-1", null));
    await act(async () => {
      await result.current.toggle();
    });
    expect(reveal).toHaveBeenCalledWith("sec-1", { cache: "no-store" });
    expect(result.current).toMatchObject({ value: null, revealed: false, failed: true });
  });
});
