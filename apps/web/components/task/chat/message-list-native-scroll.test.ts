import { describe, expect, it, vi } from "vitest";
import type { Message } from "@/lib/types/http";
import type { RenderItem } from "@/hooks/use-processed-messages";
import {
  captureVisibleReadingAnchor,
  measureReadingAnchorCorrection,
  resolveActivityInspectionScrollTop,
  resolveCompetingInitialScrollOwner,
  shouldPreserveFollowOnScroll,
} from "./message-list-native-scroll";

const noProgrammaticLock = () => false;

describe("resolveActivityInspectionScrollTop", () => {
  it("reveals only the clipped bottom of an older group", () => {
    expect(
      resolveActivityInspectionScrollTop({
        scrollTop: 240,
        maxScrollTop: 900,
        anchorTopBefore: 380,
        anchorTopAfter: 380,
        revealOverflow: 52,
      }),
    ).toBe(292);
  });

  it("clamps the reveal to the available scroll range", () => {
    expect(
      resolveActivityInspectionScrollTop({
        scrollTop: 140,
        maxScrollTop: 160,
        anchorTopBefore: 210,
        anchorTopAfter: 210,
        revealOverflow: 72,
      }),
    ).toBe(160);
  });

  it("keeps an anchored disclosure still when it already fits", () => {
    expect(
      resolveActivityInspectionScrollTop({
        scrollTop: 140,
        maxScrollTop: 600,
        anchorTopBefore: 210,
        anchorTopAfter: 210,
        revealOverflow: 0,
      }),
    ).toBe(140);
  });

  it("holds the activated header at the nearest valid edge after a collapse", () => {
    expect(
      resolveActivityInspectionScrollTop({
        scrollTop: 400,
        maxScrollTop: 400,
        anchorTopBefore: 180,
        anchorTopAfter: 280,
        revealOverflow: 0,
      }),
    ).toBe(400);
  });

  it("adds the header displacement needed to preserve its position", () => {
    expect(
      resolveActivityInspectionScrollTop({
        scrollTop: 200,
        maxScrollTop: 600,
        anchorTopBefore: 180,
        anchorTopAfter: 280,
        revealOverflow: 0,
      }),
    ).toBe(300);
  });

  it("subtracts scroll when the header moves up after a disclosure change", () => {
    expect(
      resolveActivityInspectionScrollTop({
        scrollTop: 350,
        maxScrollTop: 600,
        anchorTopBefore: 280,
        anchorTopAfter: 180,
        revealOverflow: 0,
      }),
    ).toBe(250);
  });
});

describe("resolveCompetingInitialScrollOwner", () => {
  it("preserves layout and explicit message placement precedence", () => {
    expect(
      resolveCompetingInitialScrollOwner({
        hasPendingLayoutRestore: true,
        hasExplicitScrollTarget: true,
        hasUnreadDivider: true,
        enabled: true,
        isProgrammaticScrollLocked: noProgrammaticLock,
      }),
    ).toBe("layout-restore");
    expect(
      resolveCompetingInitialScrollOwner({
        hasPendingLayoutRestore: false,
        hasExplicitScrollTarget: true,
        hasUnreadDivider: true,
        enabled: true,
        isProgrammaticScrollLocked: noProgrammaticLock,
      }),
    ).toBe("explicit-target");
  });

  it("uses the unread divider and then the programmatic owner for ordinary placement", () => {
    expect(
      resolveCompetingInitialScrollOwner({
        hasPendingLayoutRestore: false,
        hasExplicitScrollTarget: false,
        hasUnreadDivider: true,
        enabled: true,
        isProgrammaticScrollLocked: noProgrammaticLock,
      }),
    ).toBe("unread-divider");
    expect(
      resolveCompetingInitialScrollOwner({
        hasPendingLayoutRestore: false,
        hasExplicitScrollTarget: false,
        hasUnreadDivider: false,
        enabled: true,
        isProgrammaticScrollLocked: () => true,
      }),
    ).toBe("programmatic-scroll");
  });

  it("keeps saved-position placement ahead of the unread divider when auto-scroll is disabled", () => {
    expect(
      resolveCompetingInitialScrollOwner({
        hasPendingLayoutRestore: false,
        hasExplicitScrollTarget: false,
        hasUnreadDivider: true,
        enabled: false,
        isProgrammaticScrollLocked: noProgrammaticLock,
      }),
    ).toBeNull();
  });
});

describe("shouldPreserveFollowOnScroll", () => {
  it("does not treat an explicit position change as content-driven movement", () => {
    expect(
      shouldPreserveFollowOnScroll(
        { scrollTop: 1400, scrollHeight: 2000 },
        { scrollTop: 0, scrollHeight: 2000 },
      ),
    ).toBe(false);
  });

  it("keeps follow when delayed content grows without moving the viewport", () => {
    expect(
      shouldPreserveFollowOnScroll(
        { scrollTop: 800, scrollHeight: 1000 },
        { scrollTop: 800, scrollHeight: 1200 },
      ),
    ).toBe(true);
  });

  it("keeps follow when native anchoring moves with inserted content", () => {
    expect(
      shouldPreserveFollowOnScroll(
        { scrollTop: 800, scrollHeight: 1000 },
        { scrollTop: 1000, scrollHeight: 1200 },
      ),
    ).toBe(true);
  });

  it("keeps follow when native anchoring only accounts for part of inserted content", () => {
    expect(
      shouldPreserveFollowOnScroll(
        { scrollTop: 800, scrollHeight: 1000 },
        { scrollTop: 900, scrollHeight: 1200 },
      ),
    ).toBe(true);
  });

  it("keeps follow when native anchoring moves with shrinking content", () => {
    expect(
      shouldPreserveFollowOnScroll(
        { scrollTop: 1877, scrollHeight: 2389 },
        { scrollTop: 1790, scrollHeight: 2302 },
      ),
    ).toBe(true);
  });

  it("does not preserve follow when movement exceeds the content shrink", () => {
    expect(
      shouldPreserveFollowOnScroll(
        { scrollTop: 1877, scrollHeight: 2389 },
        { scrollTop: 1600, scrollHeight: 2302 },
      ),
    ).toBe(false);
  });

  it("does not preserve follow when scroll movement is unrelated to content growth", () => {
    expect(
      shouldPreserveFollowOnScroll(
        { scrollTop: 800, scrollHeight: 1000 },
        { scrollTop: 500, scrollHeight: 1200 },
      ),
    ).toBe(false);
  });

  it("keeps follow when native restoration moves upward within delayed content growth", () => {
    expect(
      shouldPreserveFollowOnScroll(
        { scrollTop: 1793, scrollHeight: 2130 },
        { scrollTop: 1705, scrollHeight: 2218 },
      ),
    ).toBe(true);
  });
});

function fixtureRect(top: number, height: number): DOMRect {
  return {
    top,
    bottom: top + height,
    height,
    left: 0,
    right: 200,
    width: 200,
    x: 0,
    y: top,
    toJSON: () => ({}),
  } as DOMRect;
}

describe("captureVisibleReadingAnchor", () => {
  it("indexes rendered message rows once for long transcripts", () => {
    const root = document.createElement("div");
    vi.spyOn(root, "getBoundingClientRect").mockReturnValue(fixtureRect(0, 400));
    const rowCount = 40;
    for (let index = 0; index < rowCount; index += 1) {
      const row = document.createElement("div");
      row.id = `msg-step-${index}`;
      vi.spyOn(row, "getBoundingClientRect").mockReturnValue(fixtureRect(-1200 + index * 40, 40));
      root.append(row);
    }
    const items: RenderItem[] = Array.from({ length: rowCount }, (_, index) => ({
      type: "message" as const,
      message: { id: `step-${index}` } as Message,
    }));
    const querySpy = vi.spyOn(root, "querySelectorAll");
    const snapshot = captureVisibleReadingAnchor(root, items, items);
    expect(snapshot).toEqual({ key: "step-30", offset: 0 });
    expect(querySpy).toHaveBeenCalledTimes(1);
  });
});

// @covers AC-UI-COMPACT-ACTIVITY-002.3
it("holds the visible operation when an earlier child of a tall group grows", () => {
  const root = document.createElement("div");
  vi.spyOn(root, "getBoundingClientRect").mockReturnValue(fixtureRect(0, 400));
  const parent = document.createElement("div");
  parent.id = "msg-turn-group-first";
  vi.spyOn(parent, "getBoundingClientRect").mockReturnValue(fixtureRect(-500, 1000));
  const visible = document.createElement("div");
  visible.dataset.activityEntry = "second";
  vi.spyOn(visible, "getBoundingClientRect").mockReturnValue(fixtureRect(36, 30));
  parent.append(visible);
  root.append(parent);
  const group: RenderItem = {
    type: "turn_group",
    id: "turn-group-first",
    turnId: "turn",
    messages: [{ id: "first" }, { id: "second" }] as Message[],
  };
  const snapshot = captureVisibleReadingAnchor(root, [group], [group]);
  expect(snapshot?.offset).toBe(36);
  vi.mocked(visible.getBoundingClientRect).mockReturnValue(fixtureRect(66, 30));
  Object.defineProperties(root, { scrollHeight: { value: 1000 }, clientHeight: { value: 400 } });
  expect(measureReadingAnchorCorrection(root, snapshot!)).toBe(30);
});
