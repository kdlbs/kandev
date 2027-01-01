"use client";

import { createContext, useMemo, useRef, type ReactNode, type SyntheticEvent } from "react";

export type CardUserGestureController = {
  consume: () => boolean;
};

const DENY_GESTURE: CardUserGestureController = {
  consume: () => false,
};

export const CardUserGestureContext = createContext<CardUserGestureController>(DENY_GESTURE);

export function CardUserGestureBoundary({ children }: { children: ReactNode }) {
  const tokenRef = useRef<{ active: boolean }>({ active: false });
  const controller = useMemo<CardUserGestureController>(
    () => ({
      consume() {
        if (!tokenRef.current.active) return false;
        tokenRef.current.active = false;
        return true;
      },
    }),
    [],
  );

  const arm = (event: SyntheticEvent) => {
    if (!event.nativeEvent.isTrusted) return;
    const token = { active: true };
    tokenRef.current = token;
    window.setTimeout(() => {
      token.active = false;
    }, 0);
  };

  const clear = () => {
    tokenRef.current.active = false;
  };

  return (
    <CardUserGestureContext.Provider value={controller}>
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
