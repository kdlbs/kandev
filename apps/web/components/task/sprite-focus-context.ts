import { createContext } from "react";

export type SpriteFocus = {
  sessionId: string;
  phase: "waking" | "reconnecting" | "pending";
  retry: () => Promise<void>;
};

export const SpriteFocusContext = createContext<SpriteFocus | null>(null);
