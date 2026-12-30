import { act, renderHook } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { useDevcontainerFormState } from "./use-devcontainer-form-state";

const SAVED = { devcontainer: "true", devcontainer_rebuild: "2026-12-26T00:00:00.000Z" };

function render(config: Record<string, string>) {
  return renderHook((current: Record<string, string>) => useDevcontainerFormState(current), {
    initialProps: config,
  });
}

describe("useDevcontainerFormState", () => {
  it("forgets a saved rebuild when saving removes it", () => {
    const view = render(SAVED);
    act(() => view.result.current.setUseDevcontainer(false));
    view.rerender({});
    act(() => view.result.current.setUseDevcontainer(true));
    expect(view.result.current.devcontainerRebuild).toBe("");
  });

  it("keeps a request made after the saved one", () => {
    const view = render(SAVED);
    act(() => view.result.current.requestDevcontainerRebuild());
    const requested = view.result.current.devcontainerRebuild;
    expect(requested).not.toBe(SAVED.devcontainer_rebuild);
    view.rerender({ ...SAVED, devcontainer_rebuild: "2026-12-26T12:00:00.000Z" });
    expect(view.result.current.devcontainerRebuild).toBe(requested);
  });

  it("follows a switch that somebody else saved", () => {
    const view = render(SAVED);
    view.rerender({});
    expect(view.result.current.useDevcontainer).toBe(false);
  });

  it("keeps a switch that was changed here", () => {
    const view = render({});
    act(() => view.result.current.setUseDevcontainer(true));
    view.rerender({ memory: "1g" });
    expect(view.result.current.useDevcontainer).toBe(true);
  });
});
