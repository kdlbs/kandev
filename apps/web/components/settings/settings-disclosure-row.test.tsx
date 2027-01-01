import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";

import { SETTINGS_TARGET_DISCLOSURE_OPEN_EVENT } from "@/lib/settings-discovery/target";

import { SettingsDisclosureRow, useDisclosureSummary } from "./settings-disclosure-row";

afterEach(cleanup);

const row = () => screen.getByRole("button", { name: /Environment variables/ });

function Editor() {
  useDisclosureSummary("2 set");
  return <input aria-label="Value" />;
}

describe("SettingsDisclosureRow", () => {
  it("shows the published value and keeps a draft across closing", () => {
    render(
      <SettingsDisclosureRow label="Environment variables">
        <Editor />
      </SettingsDisclosureRow>,
    );

    expect(row().textContent).toContain("2 set");
    expect(row().getAttribute("aria-expanded")).toBe("false");
    fireEvent.click(row());
    fireEvent.change(screen.getByLabelText("Value"), { target: { value: "draft" } });
    fireEvent.click(row());
    fireEvent.click(row());

    expect((screen.getByLabelText("Value") as HTMLInputElement).value).toBe("draft");
  });

  it("opens for a blocked save and for a search result", () => {
    const view = (revealToken: number) => (
      <SettingsDisclosureRow label="Environment variables" revealToken={revealToken} testId="row">
        <Editor />
      </SettingsDisclosureRow>
    );
    const { rerender } = render(view(0));

    rerender(view(1));
    expect(row().getAttribute("aria-expanded")).toBe("true");

    fireEvent.click(row());
    fireEvent(screen.getByTestId("row"), new Event(SETTINGS_TARGET_DISCLOSURE_OPEN_EVENT));
    expect(row().getAttribute("aria-expanded")).toBe("true");
  });
});
