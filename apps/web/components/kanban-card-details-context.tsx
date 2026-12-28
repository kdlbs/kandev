"use client";

import { createContext, useContext, type ReactNode } from "react";

const KanbanCardDetailsContext = createContext(true);

export function KanbanCardDetailsProvider({
  value,
  children,
}: {
  value: boolean;
  children: ReactNode;
}) {
  return (
    <KanbanCardDetailsContext.Provider value={value}>{children}</KanbanCardDetailsContext.Provider>
  );
}

export function useKanbanCardDetailsPreference(): boolean {
  return useContext(KanbanCardDetailsContext);
}
