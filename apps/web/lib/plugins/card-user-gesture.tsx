"use client";

import {
  createContext,
  useCallback,
  useContext,
  useMemo,
  useRef,
  type ReactNode,
  type SyntheticEvent,
} from "react";

export type CardUserGestureGate = {
  consume(): boolean;
};

const DENY_GESTURE: CardUserGestureGate = {
  consume: () => false,
};

export const CardUserGestureContext = createContext<CardUserGestureGate>(DENY_GESTURE);

export function useCardUserGestureGate(): CardUserGestureGate {
  return useContext(CardUserGestureContext);
}

/**
 * Tracks a single-use trusted click or form submit that occurred inside one
 * rendered Home card. Background timers and global page activation cannot arm
 * or consume this gate.
 */
export function CardUserGestureBoundary({ children }: { children: ReactNode }) {
  const tokenRef = useRef(0);

  const arm = useCallback((event: SyntheticEvent) => {
    if (event.nativeEvent.isTrusted !== true) {
      return;
    }
    const armed = tokenRef.current + 1;
    tokenRef.current = armed;
    // Defer fallback clear past Chromium's microtask checkpoint between React's
    // root capture and bubble listeners; the bubble handler clears synchronously.
    window.setTimeout(() => {
      if (tokenRef.current === armed) {
        tokenRef.current = 0;
      }
    }, 0);
  }, []);

  const clear = useCallback(() => {
    tokenRef.current = 0;
  }, []);

  const gate = useMemo<CardUserGestureGate>(
    () => ({
      consume() {
        if (tokenRef.current === 0) {
          return false;
        }
        tokenRef.current = 0;
        return true;
      },
    }),
    [],
  );

  return (
    <CardUserGestureContext.Provider value={gate}>
      <div
        className="contents"
        onClickCapture={arm}
        onSubmitCapture={arm}
        onClick={clear}
        onSubmit={clear}
      >
        {children}
      </div>
    </CardUserGestureContext.Provider>
  );
}
