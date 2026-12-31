"use client";

import type { ReactElement } from "react";
import type { RenderItem } from "@/hooks/use-processed-messages";
import { getItemKey } from "./message-list-shared";
import { isImageOnlyMessage } from "./types";

export const IMAGE_STRIP_TEST_ID = "agent-image-strip";

export type ImageStripOptions = {
  /** Image-only rows that carry an adjacent card, divider, or fallback and stay standalone. */
  excludedItemKeys?: ReadonlySet<string>;
};

type MessageRenderItem = Extract<RenderItem, { type: "message" }>;

function isStripRow(item: RenderItem, options: ImageStripOptions): item is MessageRenderItem {
  if (item.type !== "message" || !isImageOnlyMessage(item.message)) return false;
  return !options.excludedItemKeys?.has(getItemKey(item));
}

/** Maps each image-only row key to the strip key of the first image in its run. */
export function imageStripKeyByItem(
  items: readonly RenderItem[],
  options: ImageStripOptions = {},
): Map<string, string> {
  const strips = new Map<string, string>();
  let stripKey: string | null = null;
  let turnId: string | null = null;
  for (const item of items) {
    if (!isStripRow(item, options)) {
      stripKey = null;
      turnId = null;
      continue;
    }
    const key = getItemKey(item);
    const itemTurnId = item.message.turn_id || null;
    if (stripKey !== null && itemTurnId !== null && itemTurnId === turnId) {
      strips.set(key, stripKey);
      continue;
    }
    stripKey = key;
    turnId = itemTurnId;
    strips.set(key, key);
  }
  return strips;
}

/**
 * Wraps consecutive image-only rows of one turn in a flex-wrap container.
 * Each strip stays keyed by its first image so later appends preserve row instances.
 */
export function wrapImageStrips(
  rows: ReactElement[],
  items: readonly RenderItem[],
  options: ImageStripOptions = {},
): ReactElement[] {
  const stripByItem = imageStripKeyByItem(items, options);
  if (stripByItem.size === 0) return rows;

  const result: ReactElement[] = [];
  let currentKey: string | null = null;
  let currentRows: ReactElement[] = [];
  const flush = () => {
    if (currentKey === null) return;
    result.push(
      <div key={currentKey} data-testid={IMAGE_STRIP_TEST_ID} className="flex flex-wrap gap-x-2">
        {currentRows}
      </div>,
    );
    currentKey = null;
    currentRows = [];
  };

  for (const row of rows) {
    const itemKey = row.key == null ? null : String(row.key);
    const stripKey = itemKey === null ? undefined : stripByItem.get(itemKey);
    if (stripKey === undefined) {
      flush();
      result.push(row);
      continue;
    }
    if (currentKey !== stripKey) {
      flush();
      currentKey = stripKey;
    }
    currentRows.push(row);
  }
  flush();
  return result;
}
