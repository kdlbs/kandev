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

/** A synchronous draft whose operations follow the same rules as a real composer. */
function draftCapability(initial = "") {
  const field = { value: initial, mounted: true, submits: true };
  const capability = createPluginComposerCapability({
    insertText: (text) => {
      field.value += text;
      return true;
    },
    focus: () => true,
    submit: async () => field.submits,
    draft: {
      insertLineBreak: () => {
        field.value += "\n";
        return true;
      },
      clear: () => {
        field.value = "";
        return true;
      },
      capture: () => {
        const { value } = field;
        if (!field.mounted) return null;
        return {
          key: value,
          restore: () => {
            field.value = value;
            return true;
          },
        };
      },
    },
  });
  capability.attach();
  return { api: capability.api, capability, field };
}

describe("composer draft commands", () => {
  it("undoes text, line breaks and clears one at a time, newest first", () => {
    const { api, field } = draftCapability("typed ");
    expect(api.insertText("one")).toEqual({ status: "inserted" });
    expect(api.insertLineBreak?.()).toEqual({ status: "inserted" });
    expect(api.clear?.()).toEqual({ status: "cleared" });
    expect(field.value).toBe("");

    const restored = ["typed one\n", "typed one", "typed "];
    for (const value of restored) {
      expect(api.undo?.()).toEqual({ status: "undone" });
      expect(field.value).toBe(value);
    }
    expect(api.undo?.()).toEqual({ status: "nothing" });
    expect(field.value).toBe("typed ");
  });

  it("does not record a clear of an empty draft", () => {
    const { api } = draftCapability();
    expect(api.clear?.()).toEqual({ status: "nothing" });
    expect(api.undo?.()).toEqual({ status: "nothing" });
  });

  it("never overwrites an edit made after the last change", () => {
    const { api, field } = draftCapability();
    api.insertText("one");
    field.value = "one, edited by hand";
    expect(api.undo?.()).toEqual({ status: "nothing" });
    expect(field.value).toBe("one, edited by hand");
  });

  it("forgets stale changes even if the draft later returns to a recorded state", () => {
    const { api, capability, field } = draftCapability("secret");
    api.clear?.();
    field.value = "next message";
    capability.discardStaleHistory();
    field.value = "";
    expect(api.undo?.()).toEqual({ status: "nothing" });
  });

  it("drops the history after a submit but keeps it when the submit is blocked", async () => {
    const { api, field } = draftCapability();
    api.insertText("one");
    field.submits = false;
    await api.submit();
    expect(api.undo?.()).toEqual({ status: "undone" });

    api.insertText("two");
    field.submits = true;
    await api.submit();
    expect(api.undo?.()).toEqual({ status: "nothing" });
  });

  it("fails closed without an editor and after revocation", () => {
    const { api, capability, field } = draftCapability();
    api.insertText("one");
    field.mounted = false;
    expect(api.undo?.()).toEqual({ status: "unavailable" });
    field.mounted = true;
    capability.revoke();
    expect(api.undo?.()).toEqual({ status: "unavailable" });
    expect(api.clear?.()).toEqual({ status: "unavailable" });
    expect(api.insertLineBreak?.()).toEqual({ status: "unavailable" });
    expect(field.value).toBe("one");
  });
});
