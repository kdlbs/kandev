import {
  useCallback,
  useLayoutEffect,
  useRef,
  useState,
  type FocusEvent,
  type KeyboardEvent,
} from "react";

const EDITABLE_TARGETS = 'input, textarea, select, [contenteditable="true"], [role="textbox"]';
const INTERACTIVE_TARGETS =
  'button, a, [role="button"], [role="link"], [role="menuitem"], [role="option"]';
const INBOX_ROW_SELECTOR = "[data-inbox-row]";

function hasOpenOverlay(): boolean {
  return Boolean(
    document.querySelector(
      '[role="dialog"][data-state="open"], [role="dialog"][aria-modal="true"], [role="menu"][data-state="open"], [role="listbox"][data-state="open"]',
    ),
  );
}

function eventIsIgnored(target: EventTarget | null): boolean {
  if (!(target instanceof Element)) return true;
  return Boolean(
    target.closest(EDITABLE_TARGETS) || target.closest(INTERACTIVE_TARGETS) || hasOpenOverlay(),
  );
}

function focusAdjacentRow(rows: HTMLElement[], index: number, direction: -1 | 1) {
  const adjacent = rows[index + direction];
  if (!adjacent) return false;
  adjacent.focus();
  return true;
}

function moveFocusedRow(event: KeyboardEvent<HTMLDivElement>, rows: HTMLElement[], index: number) {
  if (event.key === "j" || event.key === "ArrowDown") {
    if (focusAdjacentRow(rows, index, 1)) event.preventDefault();
    return true;
  }
  if (event.key === "k" || event.key === "ArrowUp") {
    if (focusAdjacentRow(rows, index, -1)) event.preventDefault();
    return true;
  }
  return false;
}

function rowActionForKey(row: HTMLElement, key: string): HTMLElement | null {
  if (key === "Enter") {
    return (
      row.querySelector<HTMLElement>("[data-inbox-enter-focus]") ??
      row.querySelector<HTMLElement>("[data-inbox-main-action]")
    );
  }
  if (key.toLowerCase() === "o") return row.querySelector<HTMLElement>("[data-inbox-open-task]");
  if (key.toLowerCase() === "s")
    return row.querySelector<HTMLElement>("[data-inbox-snooze-trigger]");
  return null;
}

function dispatchKey(target: HTMLElement, key: string) {
  target.focus();
  target.dispatchEvent(new KeyboardEvent("keydown", { key, bubbles: true, cancelable: true }));
}

/** Opens the row menu at its snooze durations, as if the keys were pressed in turn. */
function openSnoozeDurations(trigger: HTMLButtonElement) {
  dispatchKey(trigger, "ArrowDown");
  requestAnimationFrame(() => {
    const snooze = document.querySelector<HTMLElement>(
      '[role="menu"][data-state="open"] [data-inbox-snooze-durations]',
    );
    if (snooze) dispatchKey(snooze, "ArrowRight");
  });
}

function activateRowAction(event: KeyboardEvent<HTMLDivElement>, row: HTMLElement) {
  const action = rowActionForKey(row, event.key);
  if (!action) return;
  if (event.key.toLowerCase() === "s") {
    if (!(action instanceof HTMLButtonElement) || action.disabled) return;
    event.preventDefault();
    openSnoozeDurations(action);
    return;
  }
  event.preventDefault();
  if (event.key === "Enter" && action.hasAttribute("data-inbox-enter-focus")) {
    action.focus();
    return;
  }
  action.click();
}

export function useInboxListKeys(rowKeys: readonly string[]) {
  const listRef = useRef<HTMLDivElement>(null);
  const [focusedKey, setFocusedKey] = useState<string | null>(rowKeys[0] ?? null);
  const focusedKeyRef = useRef<string | null>(rowKeys[0] ?? null);
  const focusedIndexRef = useRef(0);
  const listHasFocusRef = useRef(false);

  const onFocusCapture = useCallback(
    (event: FocusEvent<HTMLDivElement>) => {
      const target = event.target;
      if (!(target instanceof Element)) return;
      const row = target.closest<HTMLElement>(INBOX_ROW_SELECTOR);
      if (!row || !listRef.current?.contains(row)) return;
      const key = row.dataset.inboxRowKey;
      const index = key ? rowKeys.indexOf(key) : -1;
      if (key && index >= 0) {
        listHasFocusRef.current = true;
        focusedKeyRef.current = key;
        focusedIndexRef.current = index;
        setFocusedKey(key);
      }
    },
    [rowKeys],
  );

  const onBlurCapture = useCallback((event: FocusEvent<HTMLDivElement>) => {
    const nextTarget = event.relatedTarget;
    if (nextTarget instanceof Element && nextTarget.closest('[role="menu"]')) return;
    if (nextTarget instanceof Node && !listRef.current?.contains(nextTarget)) {
      listHasFocusRef.current = false;
    }
  }, []);

  const onKeyDown = useCallback((event: KeyboardEvent<HTMLDivElement>) => {
    if (
      event.altKey ||
      event.ctrlKey ||
      event.metaKey ||
      event.shiftKey ||
      eventIsIgnored(event.target)
    )
      return;
    const target = event.target;
    if (!(target instanceof Element)) return;
    const row = target.closest<HTMLElement>(INBOX_ROW_SELECTOR);
    const list = listRef.current;
    if (!row || !list?.contains(row)) return;
    const rows = Array.from(list.querySelectorAll<HTMLElement>(INBOX_ROW_SELECTOR));
    const index = rows.indexOf(row);
    if (index < 0) return;

    if (moveFocusedRow(event, rows, index)) return;
    activateRowAction(event, row);
  }, []);

  useLayoutEffect(() => {
    if (!focusedKeyRef.current && rowKeys.length > 0) {
      focusedKeyRef.current = rowKeys[0];
      focusedIndexRef.current = 0;
      setFocusedKey(rowKeys[0]);
      return;
    }
    if (!listHasFocusRef.current) return;
    const currentIndex = focusedKeyRef.current ? rowKeys.indexOf(focusedKeyRef.current) : -1;
    if (currentIndex >= 0) {
      focusedIndexRef.current = currentIndex;
      return;
    }
    const fallbackIndex = Math.min(focusedIndexRef.current, rowKeys.length - 1);
    const fallbackKey = fallbackIndex >= 0 ? rowKeys[fallbackIndex] : null;
    focusedKeyRef.current = fallbackKey;
    setFocusedKey(fallbackKey);
    const fallback = fallbackKey
      ? Array.from(listRef.current?.querySelectorAll<HTMLElement>(INBOX_ROW_SELECTOR) ?? []).find(
          (candidate) => candidate.dataset.inboxRowKey === fallbackKey,
        )
      : listRef.current;
    fallback?.focus();
    focusedIndexRef.current = Math.max(0, fallbackIndex);
  }, [rowKeys]);

  return { listRef, focusedKey, onFocusCapture, onBlurCapture, onKeyDown };
}
