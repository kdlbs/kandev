import { StrictMode, useLayoutEffect, type ReactNode } from "react";
import { renderHook } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import {
  composerIdentity,
  composerInsertionText,
  createPluginComposerCapability,
  useStablePluginComposerCapability,
} from "./composer-capability";
import type { PluginComposerInterruptResult } from "./types";

/** One mounted task-chat composer, used wherever the identity is incidental. */
const COMPOSER = "task-chat:t1:s1";

function strictWrapper({ children }: { children: ReactNode }) {
  return <StrictMode>{children}</StrictMode>;
}

describe("composerInsertionText", () => {
  it("trims and ignores an empty transcript", () => {
    expect(composerInsertionText("   ", "a")).toBe("");
    expect(composerInsertionText("", "")).toBe("");
  });

  it("adds one space only when the preceding character is not whitespace", () => {
    expect(composerInsertionText("  world  ", "o")).toBe(" world");
    expect(composerInsertionText("world", " ")).toBe("world");
    expect(composerInsertionText("world", "\n")).toBe("world");
    expect(composerInsertionText("world", "")).toBe("world");
  });
});

describe("composerIdentity", () => {
  it("separates surfaces, tasks and sessions", () => {
    const ids = [
      composerIdentity("task-chat", "t1", "s1"),
      composerIdentity("task-chat", "t1", "s2"),
      composerIdentity("task-chat", "t2", "s1"),
      composerIdentity("quick-chat", "t1", "s1"),
      composerIdentity("task-create", null, null),
      composerIdentity("new-session", "t1", null),
    ];
    expect(new Set(ids).size).toBe(ids.length);
  });

  it("is stable for the same composer", () => {
    expect(composerIdentity("task-chat", "t1", "s1")).toBe(
      composerIdentity("task-chat", "t1", "s1"),
    );
  });
});

describe("useStablePluginComposerCapability", () => {
  it("exposes native interrupt only while the original composer is mounted", async () => {
    const interrupt = vi.fn(async () => ({ status: "cancelled" as const }));
    const { result, rerender } = renderHook(
      ({ identity }) =>
        useStablePluginComposerCapability(
          {
            insertText: () => true,
            focus: () => true,
            submit: async () => true,
            interrupt,
          },
          identity,
        ),
      { initialProps: { identity: COMPOSER } },
    );
    const previous = result.current;
    await expect(previous.interrupt?.(new AbortController().signal)).resolves.toEqual({
      status: "cancelled",
    });
    rerender({ identity: "task-chat:t1:s2" });
    await expect(previous.interrupt?.(new AbortController().signal)).resolves.toEqual({
      status: "unavailable",
    });
    expect(interrupt).toHaveBeenCalledOnce();
  });

  it("revokes an interrupt handle before publishing a replacement composer", async () => {
    const interrupt = vi.fn(async () => ({ status: "cancelled" as const }));
    let duringCommit: Promise<PluginComposerInterruptResult> | undefined;
    const { result, rerender } = renderHook(
      ({ identity }) => {
        const capability = useStablePluginComposerCapability(
          { insertText: () => true, focus: () => true, submit: async () => true, interrupt },
          identity,
        );
        useLayoutEffect(() => {
          if (identity !== COMPOSER)
            duringCommit = previous?.interrupt?.(new AbortController().signal);
        }, [identity]);
        return capability;
      },
      { initialProps: { identity: COMPOSER } },
    );
    const previous = result.current;
    rerender({ identity: "task-chat:t1:s2" });
    await expect(duringCommit).resolves.toEqual({ status: "unavailable" });
    expect(interrupt).not.toHaveBeenCalled();
  });

  it("keeps one capability object across re-renders", () => {
    const { result, rerender } = renderHook(
      (submittable: boolean) =>
        useStablePluginComposerCapability(
          {
            insertText: () => true,
            focus: () => true,
            submit: async () => submittable,
          },
          COMPOSER,
        ),
      { initialProps: false },
    );

    const first = result.current;
    rerender(true);
    expect(result.current).toBe(first);
  });

  it("revalidates the native gate at call time rather than at handout time", async () => {
    const { result, rerender } = renderHook(
      (submittable: boolean) =>
        useStablePluginComposerCapability(
          {
            insertText: () => true,
            focus: () => true,
            submit: async () => submittable,
          },
          COMPOSER,
        ),
      { initialProps: false },
    );

    // A plugin that captured the capability while submit was blocked...
    const captured = result.current;
    await expect(captured.submit()).resolves.toEqual({ status: "blocked" });

    // ...still submits once the native form becomes submittable.
    rerender(true);
    await expect(captured.submit()).resolves.toEqual({ status: "submitted" });
  });
});

describe("composer lifetime", () => {
  it("survives a StrictMode remount so a long-running plugin action still works", async () => {
    const insertText = vi.fn(() => true);
    const { result } = renderHook(
      () =>
        useStablePluginComposerCapability(
          {
            insertText,
            focus: () => true,
            submit: async () => true,
          },
          COMPOSER,
        ),
      { wrapper: strictWrapper },
    );

    expect(result.current.insertText("hello")).toEqual({ status: "inserted" });
    await expect(result.current.submit()).resolves.toEqual({ status: "submitted" });
    expect(insertText).toHaveBeenCalledWith("hello");
  });

  it("revokes the previous handle when the composer's identity changes", async () => {
    // Task chat is not remounted on a session switch (ChatInputContainer is
    // keyed only by clarificationKey), so without an identity key a handle
    // captured on session A would retarget session B's editor.
    const { result, rerender } = renderHook(
      (identity: string) =>
        useStablePluginComposerCapability(
          {
            insertText: () => true,
            focus: () => true,
            submit: async () => true,
          },
          identity,
        ),
      { initialProps: COMPOSER },
    );

    const capturedOnSessionA = result.current;
    rerender("task-chat:t1:s2");

    expect(result.current).not.toBe(capturedOnSessionA);
    expect(capturedOnSessionA.insertText("late transcript")).toEqual({ status: "unavailable" });
    await expect(capturedOnSessionA.submit()).resolves.toEqual({ status: "unavailable" });
    // The freshly issued handle drives the new composer normally.
    expect(result.current.insertText("hello")).toEqual({ status: "inserted" });
  });

  it("fails closed once the composer unmounts", async () => {
    const insertText = vi.fn(() => true);
    const { result, unmount } = renderHook(() =>
      useStablePluginComposerCapability(
        {
          insertText,
          focus: () => true,
          submit: async () => true,
        },
        COMPOSER,
      ),
    );

    const captured = result.current;
    unmount();

    expect(captured.insertText("hello")).toEqual({ status: "unavailable" });
    expect(captured.focus()).toEqual({ status: "unavailable" });
    await expect(captured.submit()).resolves.toEqual({ status: "unavailable" });
    expect(insertText).not.toHaveBeenCalled();
  });
});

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
