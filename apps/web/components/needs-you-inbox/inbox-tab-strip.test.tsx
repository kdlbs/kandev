import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { TabsContent } from "@kandev/ui/tabs";
import type { ReactNode } from "react";
import { InboxTabStrip } from "./inbox-tab-strip";

const snoozedBadgeTestId = "inbox-tab-snoozed-badge";
import type { InboxTab } from "@/lib/failed-inbox/inbox-tab";

function renderStrip(
  overrides: Partial<{
    selectedTab: InboxTab;
    onSelectTab: (tab: InboxTab) => void;
    needsYouCount: number;
    needsYouHasMore: boolean;
    needsYouIncomplete: boolean;
    updatesCount: number | undefined;
    updatesHasMore: boolean;
    updatesStatus: "idle" | "loading" | "ready" | "error";
    snoozedCount: number | undefined;
    snoozedTruncated: boolean;
    snoozedIncomplete: boolean;
    historyCount: number;
    children?: ReactNode;
  }> = {},
) {
  return render(
    <InboxTabStrip
      selectedTab="needs-you"
      onSelectTab={vi.fn()}
      needsYouCount={0}
      needsYouHasMore={false}
      needsYouIncomplete={false}
      updatesCount={undefined}
      updatesHasMore={false}
      updatesStatus="idle"
      snoozedCount={undefined}
      snoozedTruncated={false}
      historyCount={0}
      {...overrides}
    />,
  );
}

afterEach(() => cleanup());

describe("InboxTabStrip", () => {
  it("renders Needs you, Updates, Snoozed, and History in order", () => {
    renderStrip();
    const tabs = screen.getAllByRole("tab");
    expect(tabs).toHaveLength(4);
    expect(tabs[0].textContent).toContain("Needs you");
    expect(tabs[1].textContent).toContain("Updates");
    expect(tabs[2].textContent).toContain("Snoozed");
    expect(tabs[3].textContent).toContain("History");
  });

  it("calls onSelectTab with the clicked tab value", () => {
    const onSelectTab = vi.fn();
    renderStrip({ onSelectTab });
    fireEvent.mouseDown(screen.getByTestId("inbox-tab-snoozed"));
    expect(onSelectTab).toHaveBeenCalledWith("snoozed");
  });

  it("renders capped and incomplete count labels", () => {
    const { rerender } = renderStrip({ needsYouCount: 50, needsYouHasMore: true });
    expect(screen.getByTestId("inbox-tab-needs-you-badge").textContent).toBe("50+");
    rerender(
      <InboxTabStrip
        selectedTab="needs-you"
        onSelectTab={vi.fn()}
        needsYouCount={50}
        needsYouHasMore={true}
        needsYouIncomplete={true}
        snoozedCount={0}
        snoozedTruncated={false}
        snoozedIncomplete={true}
        historyCount={0}
      />,
    );
    expect(screen.getByTestId("inbox-tab-needs-you-badge").textContent).toBe("50 !");
    expect(screen.getByTestId(snoozedBadgeTestId).textContent).toBe("!");
  });

  it("renders a snoozed badge only when its count is non-zero", () => {
    const { rerender } = renderStrip();
    expect(screen.queryByTestId(snoozedBadgeTestId)).toBeNull();
    rerender(
      <InboxTabStrip
        selectedTab="needs-you"
        onSelectTab={vi.fn()}
        needsYouCount={0}
        needsYouHasMore={false}
        snoozedCount={3}
        snoozedTruncated={false}
        historyCount={0}
      />,
    );
    expect(screen.getByTestId(snoozedBadgeTestId).textContent).toBe("3");
  });

  it("renders a capped snoozed count", () => {
    renderStrip({ snoozedCount: 50, snoozedTruncated: true });
    expect(screen.getByTestId("inbox-tab-snoozed-badge").textContent).toBe("50+");
  });

  it("renders a history count and connects its panel", () => {
    renderStrip({
      selectedTab: "history",
      historyCount: 3,
      children: <TabsContent value="history">History</TabsContent>,
    });
    const tab = screen.getByTestId("inbox-tab-history");
    const panel = screen.getByRole("tabpanel");
    expect(tab.textContent).toContain("3");
    expect(tab.getAttribute("aria-controls")).toBe(panel.getAttribute("id"));
    expect(panel.getAttribute("aria-labelledby")).toBe(tab.getAttribute("id"));
  });

  it("keeps coarse-pointer tab triggers at least 44px tall", () => {
    renderStrip();
    for (const tab of screen.getAllByRole("tab")) expect(tab.className).toContain("min-h-[44px]");
  });

  it("shows a capped Updates count only after a successful read", () => {
    const { rerender } = renderStrip({
      updatesCount: 50,
      updatesHasMore: true,
      updatesStatus: "ready",
    });
    expect(screen.getByTestId("inbox-tab-updates-badge").textContent).toBe("50+");
    rerender(
      <InboxTabStrip
        selectedTab="updates"
        onSelectTab={vi.fn()}
        needsYouCount={0}
        needsYouHasMore={false}
        updatesCount={undefined}
        updatesHasMore={false}
        updatesStatus="error"
        snoozedCount={undefined}
        snoozedTruncated={false}
        historyCount={0}
      />,
    );
    expect(screen.queryByTestId("inbox-tab-updates-badge")).toBeNull();
  });
});
