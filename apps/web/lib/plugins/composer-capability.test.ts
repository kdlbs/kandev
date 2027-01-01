import { describe, expect, it, vi } from "vitest";
import { createPluginComposerCapability } from "./composer-capability";

describe("createPluginComposerCapability", () => {
  it.each(["before attachment", "after revocation"])("fails closed %s", async (phase) => {
    const insertText = vi.fn(() => true);
    const focus = vi.fn(() => true);
    const submit = vi.fn(async () => true);
    const interrupt = vi.fn(async () => ({ status: "cancelled" as const }));
    const capability = createPluginComposerCapability({ insertText, focus, submit, interrupt });

    if (phase === "after revocation") capability.attach()();

    expect(capability.api.insertText("hello")).toEqual({ status: "unavailable" });
    expect(capability.api.focus()).toEqual({ status: "unavailable" });
    await expect(capability.api.submit()).resolves.toEqual({ status: "unavailable" });
    await expect(capability.api.interrupt?.(new AbortController().signal)).resolves.toEqual({
      status: "unavailable",
    });
    expect(interrupt).not.toHaveBeenCalled();
    expect(insertText).not.toHaveBeenCalled();
    expect(focus).not.toHaveBeenCalled();
    expect(submit).not.toHaveBeenCalled();
  });

  it("maps native operations to public outcomes", async () => {
    const capability = createPluginComposerCapability({
      insertText: () => true,
      focus: () => true,
      submit: async () => false,
    });

    capability.attach();
    expect(capability.api.insertText("hello")).toEqual({ status: "inserted" });
    expect(capability.api.focus()).toEqual({ status: "focused" });
    await expect(capability.api.submit()).resolves.toEqual({ status: "blocked" });
  });
});
