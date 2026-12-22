import { createContext, useContext, useState, type ReactNode } from "react";
import { getKeydownElement, isCompositionEvent, isEditableElement } from "./utils";

type ShortcutEvent = "keydown" | "keyup";
type ShortcutListener = (event: KeyboardEvent) => void;
type KeyboardTarget = Window | Document;

function listen(
  target: KeyboardTarget,
  type: ShortcutEvent,
  listener: ShortcutListener,
  capture: boolean,
) {
  target.addEventListener(type, listener as EventListener, capture);
  return () => target.removeEventListener(type, listener as EventListener, capture);
}

function listenOnHost(type: ShortcutEvent, listener: ShortcutListener, capture = false) {
  return listen(window, type, listener, capture);
}

function listenForHostBlur(listener: () => void) {
  window.addEventListener("blur", listener);
  return () => window.removeEventListener("blur", listener);
}

const EDITING_KEYS = new Set([
  "Backspace",
  "Delete",
  "Enter",
  "Tab",
  "ArrowUp",
  "ArrowDown",
  "ArrowLeft",
  "ArrowRight",
  "Home",
  "End",
  "PageUp",
  "PageDown",
]);

function shouldDispatchInCanvas(event: KeyboardEvent) {
  if (event.defaultPrevented || isCompositionEvent(event)) return false;
  const target = getKeydownElement(event);
  const editing = isEditableElement(target) || target?.tagName === "SELECT";
  return (
    !editing ||
    event.type === "keyup" ||
    event.ctrlKey ||
    event.metaKey ||
    event.altKey ||
    (Array.from(event.key).length !== 1 && !EDITING_KEYS.has(event.key))
  );
}

function createShortcutTargets() {
  type Attach = (canvas: Document) => () => void;
  const canvases = new Map<Document, Map<Attach, () => void>>();
  const subscriptions = new Set<Attach>();

  function subscribeToCanvases(attach: Attach) {
    subscriptions.add(attach);
    for (const [canvas, cleanups] of canvases) cleanups.set(attach, attach(canvas));
    return () => {
      subscriptions.delete(attach);
      for (const cleanups of canvases.values()) {
        cleanups.get(attach)?.();
        cleanups.delete(attach);
      }
    };
  }

  return {
    addCanvas(canvas: Document) {
      const cleanups = new Map<Attach, () => void>();
      canvases.set(canvas, cleanups);
      for (const attach of subscriptions) cleanups.set(attach, attach(canvas));
      return () => {
        canvases.delete(canvas);
        for (const cleanup of cleanups.values()) cleanup();
        cleanups.clear();
      };
    },
    listen(type: ShortcutEvent, listener: ShortcutListener, capture = false) {
      const cleanupHost = listenOnHost(type, listener, capture);
      const handleCanvasEvent = (event: KeyboardEvent) => {
        if (shouldDispatchInCanvas(event)) listener(event);
      };
      const cleanupCanvases = subscribeToCanvases((canvas) =>
        listen(canvas, type, handleCanvasEvent, capture),
      );
      return () => {
        cleanupCanvases();
        cleanupHost();
      };
    },
    listenForBlur(listener: () => void) {
      let pending: ReturnType<typeof setTimeout> | undefined;
      const handleBlur = () => {
        clearTimeout(pending);
        // Focus can transfer between the host and a canvas during a held shortcut.
        pending = setTimeout(() => {
          if (!document.hasFocus()) listener();
        }, 0);
      };
      const cleanupHost = listenForHostBlur(handleBlur);
      const cleanupCanvases = subscribeToCanvases((canvas) => {
        const canvasWindow = canvas.defaultView;
        canvasWindow?.addEventListener("blur", handleBlur);
        return () => canvasWindow?.removeEventListener("blur", handleBlur);
      });
      return () => {
        clearTimeout(pending);
        cleanupHost();
        cleanupCanvases();
      };
    },
  };
}

type ShortcutTargets = ReturnType<typeof createShortcutTargets>;

const Context = createContext<ShortcutTargets | null>(null);
const hostTargets: ShortcutTargets = {
  addCanvas: () => () => {},
  listen: listenOnHost,
  listenForBlur: listenForHostBlur,
};

export function ShortcutTargetProvider({ children }: { children: ReactNode }) {
  const [targets] = useState(createShortcutTargets);
  return <Context.Provider value={targets}>{children}</Context.Provider>;
}

export function useShortcutTargets() {
  return useContext(Context) ?? hostTargets;
}
