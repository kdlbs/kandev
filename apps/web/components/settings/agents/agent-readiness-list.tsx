"use client";

import { Fragment, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import type { AgentReadiness, ReadinessGroup } from "@/lib/agent-readiness";

/** The groups in display order. */
const GROUP_ORDER: readonly ReadinessGroup[] = ["ready", "sign-in", "other"];

const GROUP_HEADING_KEYS = {
  ready: "agents:readinessGroupReady",
  "sign-in": "agents:readinessGroupSignIn",
  other: "agents:readinessGroupOther",
} as const;

export type ReadinessPosition = "only" | "first" | "middle" | "last";

export type ReadinessListCard = { key: string; agent: { name: string } };

/** A polite live message. A new key makes the announcement a new node, so a repeated text is announced again. */
export type ReadinessAnnouncement = { key: number; text: string };

export type ReadinessListItem<T extends ReadinessListCard> =
  | { kind: "heading"; key: string; group: ReadinessGroup }
  | {
      kind: "row";
      key: string;
      card: T;
      readiness: AgentReadiness;
      position: ReadinessPosition;
    };

function positionOf(index: number, count: number): ReadinessPosition {
  if (count === 1) return "only";
  if (index === 0) return "first";
  return index === count - 1 ? "last" : "middle";
}

/**
 * The flat list of group headings and agent rows. A group with no rows is
 * left out. Rows keep the order they arrived in, which is the display order
 * inside each group.
 */
export function buildReadinessItems<T extends ReadinessListCard>(
  cards: readonly T[],
  readinessByName: ReadonlyMap<string, AgentReadiness>,
): ReadinessListItem<T>[] {
  const items: ReadinessListItem<T>[] = [];
  for (const group of GROUP_ORDER) {
    const members = cards.flatMap((card) => {
      const readiness = readinessByName.get(card.agent.name);
      return readiness?.group === group ? [{ card, readiness }] : [];
    });
    if (members.length === 0) continue;
    items.push({ kind: "heading", key: `group-${group}`, group });
    members.forEach(({ card, readiness }, index) => {
      items.push({
        kind: "row",
        key: card.agent.name,
        card,
        readiness,
        position: positionOf(index, members.length),
      });
    });
  }
  return items;
}

/** The border and corner classes that join a row to its neighbours in one group. */
export function readinessPositionClassName(position: ReadinessPosition): string {
  switch (position) {
    case "only":
      return "";
    case "first":
      return "rounded-b-none";
    case "middle":
      return "rounded-none border-t-0";
    case "last":
      return "rounded-t-none border-t-0";
  }
}

/**
 * Headings and rows are siblings in one keyed list. A row keeps its React
 * identity when its group changes, so an open sign-in dialog stays mounted.
 */
export function AgentReadinessList<T extends ReadinessListCard>({
  items,
  renderRow,
  announcement,
}: {
  items: readonly ReadinessListItem<T>[];
  renderRow: (item: Extract<ReadinessListItem<T>, { kind: "row" }>) => ReactNode;
  announcement: ReadinessAnnouncement | null;
}) {
  const { t } = useTranslation();
  return (
    <div className="flex flex-col" data-testid="agent-readiness-list">
      {items.map((item) =>
        item.kind === "heading" ? (
          <h3
            key={item.key}
            className="mb-2 mt-5 text-sm font-medium text-muted-foreground first:mt-0"
            data-testid={`agent-readiness-heading-${item.group}`}
          >
            {t(GROUP_HEADING_KEYS[item.group])}
          </h3>
        ) : (
          <Fragment key={item.key}>{renderRow(item)}</Fragment>
        ),
      )}
      <p role="status" aria-live="polite" className="sr-only">
        {announcement ? <span key={announcement.key}>{announcement.text}</span> : null}
      </p>
    </div>
  );
}
