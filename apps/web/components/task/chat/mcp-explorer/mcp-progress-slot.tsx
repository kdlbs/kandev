import { createContext, useState, type ReactNode } from "react";

export const McpProgressTarget = createContext<HTMLDivElement | null>(null);

// The toolbar owns the explorer. Keep its notice outside the toolbar's overflow area.
export function McpProgressSlot({ children }: { children: ReactNode }) {
  const [target, setTarget] = useState<HTMLDivElement | null>(null);
  return (
    <McpProgressTarget.Provider value={target}>
      <div ref={setTarget} className="empty:hidden" />
      {children}
    </McpProgressTarget.Provider>
  );
}
