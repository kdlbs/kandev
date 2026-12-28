"use client";

import { useCallback, useSyncExternalStore } from "react";
import {
  getKanbanCardDetailsPreference,
  setKanbanCardDetailsPreference,
  subscribeToKanbanCardDetailsPreference,
} from "@/lib/kanban/card-details-preference";

export function useKanbanCardDetails() {
  const showCardDetails = useSyncExternalStore(
    subscribeToKanbanCardDetailsPreference,
    getKanbanCardDetailsPreference,
    () => true,
  );
  const setShowCardDetails = useCallback((value: boolean) => {
    setKanbanCardDetailsPreference(value);
  }, []);

  return { showCardDetails, setShowCardDetails };
}
