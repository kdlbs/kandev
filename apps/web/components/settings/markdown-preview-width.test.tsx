import { act, cleanup, renderHook } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { StateProvider } from "@/components/state-provider";
import { useEditorsSettingsState, useSaveRequest } from "./editors-settings-state";
import { isEditorsSettingsDirty } from "./settings-dirty";

vi.mock("@/hooks/domains/settings/use-editors", () => ({ useEditors: () => ({ editors: [] }) }));
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function useHarness() {
  const state = useEditorsSettingsState();
  return { state, save: useSaveRequest(state), dirty: isEditorsSettingsDirty(state) };
}

// @covers AC-UI-MARKDOWN-PREVIEW-WIDTH-001.3
it("tracks saved widths while clean and preserves a local draft across updates", () => {
  const { result } = renderHook(useHarness, { wrapper: StateProvider });
  const receive = (width: "wide" | "compact") =>
    act(() =>
      result.current.state.setUserSettings({
        ...result.current.state.currentUserSettings,
        markdownPreviewWidth: width,
      }),
    );
  receive("wide");
  expect(result.current.state.markdownPreviewWidth).toBe("wide");
  expect(result.current.dirty).toBe(false);
  act(() => result.current.state.setMarkdownPreviewWidth("full"));
  receive("compact");
  expect(result.current.state.baselineMarkdownPreviewWidth).toBe("compact");
  expect(result.current.state.markdownPreviewWidth).toBe("full");
  expect(result.current.dirty).toBe(true);
});

// @covers AC-UI-MARKDOWN-PREVIEW-WIDTH-001.4
it("omits unchanged width and keeps a newer draft when the submitted width is acknowledged", async () => {
  const { result } = renderHook(useHarness, { wrapper: StateProvider });
  const pending = Promise.withResolvers<Response>();
  const send = vi
    .fn<typeof fetch>()
    .mockResolvedValueOnce(
      Response.json({
        settings: { markdown_preview_by_default: false, markdown_preview_width: "compact" },
      }),
    )
    .mockReturnValueOnce(pending.promise);
  vi.stubGlobal("fetch", send);
  act(() => result.current.state.setMarkdownPreviewByDefault(false));
  await act(async () => {
    await result.current.save.run();
  });
  expect(JSON.parse(String(send.mock.calls[0][1]?.body))).not.toHaveProperty(
    "markdown_preview_width",
  );
  act(() => result.current.state.setMarkdownPreviewWidth("wide"));
  let saving!: Promise<unknown>;
  act(() => {
    saving = result.current.save.run();
  });
  expect(JSON.parse(String(send.mock.calls[1][1]?.body))).toHaveProperty(
    "markdown_preview_width",
    "wide",
  );
  act(() => result.current.state.setMarkdownPreviewWidth("full"));
  await act(async () => {
    pending.resolve(
      Response.json({
        settings: { markdown_preview_width: "wide", markdown_preview_by_default: false },
      }),
    );
    await saving;
  });
  expect(result.current.state.baselineMarkdownPreviewWidth).toBe("wide");
  expect(result.current.state.markdownPreviewWidth).toBe("full");
  expect(result.current.dirty).toBe(true);
});

it("keeps a newer width that matches the old baseline while a different width saves", async () => {
  const { result } = renderHook(useHarness, { wrapper: StateProvider });
  const pending = Promise.withResolvers<Response>();
  const send = vi.fn<typeof fetch>().mockReturnValueOnce(pending.promise);
  vi.stubGlobal("fetch", send);
  act(() => result.current.state.setMarkdownPreviewWidth("wide"));
  let saving!: Promise<unknown>;
  act(() => {
    saving = result.current.save.run();
  });
  expect(JSON.parse(String(send.mock.calls[0][1]?.body))).toHaveProperty(
    "markdown_preview_width",
    "wide",
  );
  act(() => result.current.state.setMarkdownPreviewWidth("compact"));
  pending.resolve(
    Response.json({
      settings: { markdown_preview_width: "wide", markdown_preview_by_default: true },
    }),
  );
  await act(async () => {
    await saving;
  });
  expect(result.current.state.baselineMarkdownPreviewWidth).toBe("wide");
  expect(result.current.state.markdownPreviewWidth).toBe("compact");
  expect(result.current.dirty).toBe(true);
});
