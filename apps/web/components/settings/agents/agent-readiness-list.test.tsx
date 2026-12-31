import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { useEffect, useState } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { AgentReadiness, ReadinessGroup } from "@/lib/agent-readiness";
import {
  AgentReadinessList,
  buildReadinessItems,
  readinessPositionClassName,
  type ReadinessListCard,
} from "./agent-readiness-list";

const mounts = vi.hoisted(() => ({ row: 0 }));

function readiness(group: ReadinessGroup): AgentReadiness {
  return { group, reason: "none", scopeHint: false, checking: false, checkFailed: false };
}

type Card = ReadinessListCard & { agent: { name: string } };

const READY_MESSAGE = "Claude is ready to use.";

const CARDS: Card[] = ["claude", "codex", "gemini"].map((name) => ({
  key: name,
  agent: { name },
}));

/** A row with its own state, standing in for a row holding an open dialog. */
function StatefulRow({ name }: { name: string }) {
  const [clicks, setClicks] = useState(0);
  useEffect(() => {
    mounts.row += 1;
  }, []);
  return (
    <button
      type="button"
      onClick={() => setClicks((count) => count + 1)}
      data-testid={`row-${name}`}
    >
      {name}:{clicks}
    </button>
  );
}

function renderList(groups: Record<string, ReadinessGroup>) {
  const readinessByName = new Map(
    Object.entries(groups).map(([name, group]) => [name, readiness(group)]),
  );
  const items = buildReadinessItems(CARDS, readinessByName);
  return (
    <AgentReadinessList
      items={items}
      announcement={null}
      renderRow={(item) => <StatefulRow name={item.card.agent.name} />}
    />
  );
}

describe("buildReadinessItems", () => {
  it("omits empty groups and keeps the agents' order inside each group", () => {
    const items = buildReadinessItems(
      CARDS,
      new Map([
        ["claude", readiness("ready")],
        ["codex", readiness("sign-in")],
        ["gemini", readiness("sign-in")],
      ]),
    );
    expect(items.map((item) => (item.kind === "heading" ? item.group : item.key))).toEqual([
      "ready",
      "claude",
      "sign-in",
      "codex",
      "gemini",
    ]);
  });

  it("marks the first, middle and last row of a group for joined borders", () => {
    const items = buildReadinessItems(
      CARDS,
      new Map(CARDS.map((card) => [card.agent.name, readiness("other")])),
    );
    const positions = items.flatMap((item) => (item.kind === "row" ? [item.position] : []));
    expect(positions).toEqual(["first", "middle", "last"]);
    expect(readinessPositionClassName("only")).toBe("");
  });
});

describe("AgentReadinessList", () => {
  afterEach(() => {
    cleanup();
    mounts.row = 0;
  });

  it("keeps a row mounted and its state when its group changes", () => {
    const { rerender } = render(renderList({ claude: "sign-in", codex: "ready", gemini: "ready" }));
    fireEvent.click(screen.getByTestId("row-claude"));
    expect(screen.getByTestId("row-claude").textContent).toBe("claude:1");
    expect(mounts.row).toBe(3);

    rerender(renderList({ claude: "ready", codex: "ready", gemini: "ready" }));

    expect(screen.getByTestId("row-claude").textContent).toBe("claude:1");
    expect(mounts.row).toBe(3);
  });

  it("renders a real heading for each non-empty group", () => {
    render(renderList({ claude: "ready", codex: "sign-in", gemini: "other" }));
    expect(screen.getByRole("heading", { name: "Ready" })).toBeTruthy();
    expect(screen.getByRole("heading", { name: "Sign in to use" })).toBeTruthy();
    expect(screen.getByRole("heading", { name: "Other agents" })).toBeTruthy();
  });

  it("announces the live message politely", () => {
    render(
      <AgentReadinessList
        items={[]}
        announcement={{ key: 1, text: READY_MESSAGE }}
        renderRow={() => null}
      />,
    );
    const status = screen.getByRole("status");
    expect(status.getAttribute("aria-live")).toBe("polite");
    expect(status.textContent).toBe(READY_MESSAGE);
  });

  it("announces a repeated message again when its key changes", () => {
    const { rerender } = render(
      <AgentReadinessList
        items={[]}
        announcement={{ key: 1, text: READY_MESSAGE }}
        renderRow={() => null}
      />,
    );
    const firstNode = screen.getByRole("status").firstElementChild;
    rerender(
      <AgentReadinessList
        items={[]}
        announcement={{ key: 2, text: READY_MESSAGE }}
        renderRow={() => null}
      />,
    );
    const status = screen.getByRole("status");
    expect(status.textContent).toBe(READY_MESSAGE);
    // A new node is what a screen reader reports; identical text in the old node is not.
    expect(status.firstElementChild).not.toBe(firstNode);
  });
});
