import { cleanup, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";

import { ModelConfigSelector } from "@/components/model-config-selector";

const TRIGGER_TEST_ID = "model-config-trigger";
const LOADING_TEST_ID = "model-config-resolution-loading";
const LOADING_LABEL = "Loading options…";
const LOADING_ROW_LABEL = "Loading model options…";
const MODEL_ID = "model-a";
const MODEL_NAME = "Model A";

afterEach(() => {
  cleanup();
});

function renderSelector(loading: boolean, compact = false) {
  render(
    <ModelConfigSelector
      variant={compact ? "compact" : "field"}
      modelOptions={[{ id: MODEL_ID, name: MODEL_NAME }]}
      currentModel={MODEL_ID}
      onModelChange={() => {}}
      configOptionsLoading={loading}
    />,
  );
  return screen.getByTestId(TRIGGER_TEST_ID);
}

describe("ModelConfigSelector inline loading state", () => {
  it("renders loading status on the field trigger with an accented border", () => {
    const trigger = renderSelector(true);

    expect(trigger.getAttribute("aria-busy")).toBe("true");
    expect(trigger.getAttribute("data-loading")).toBe("true");
    expect(trigger.className).toContain("border-primary/50");
    expect(trigger.className).toContain("bg-muted/25");
    expect(trigger.className).toContain("dark:bg-primary/10");
    expect(within(trigger).getByText(MODEL_NAME)).toBeTruthy();
    const status = within(trigger).getByTestId(LOADING_TEST_ID);
    expect(status.textContent).toContain(LOADING_LABEL);
    expect(status.querySelector("svg.tabler-icon-loader")).toBeTruthy();
  });

  it("replaces the compact chevron with a spinner and no visible label", () => {
    const trigger = renderSelector(true, true);

    expect(trigger.getAttribute("aria-busy")).toBe("true");
    expect(trigger.querySelector("svg.tabler-icon-chevron-down")).toBeNull();
    const status = within(trigger).getByTestId(LOADING_TEST_ID);
    expect(status.querySelector("svg.tabler-icon-loader")).toBeTruthy();
    expect(status.textContent).toBe(LOADING_ROW_LABEL);
  });

  it("omits loading attributes and inline status when idle", () => {
    const trigger = renderSelector(false);

    expect(trigger.getAttribute("aria-busy")).toBeNull();
    expect(trigger.getAttribute("data-loading")).toBeNull();
    expect(within(trigger).queryByTestId(LOADING_TEST_ID)).toBeNull();
    expect(trigger.querySelector("svg.tabler-icon-chevron-down")).toBeTruthy();
  });
});
