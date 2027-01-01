import { createContext, useContext } from "react";
import type { EnvironmentFilter } from "./environment-filter";

/** Panel-wide filter shared by every source group. */
export type EnvironmentView = {
  filter: EnvironmentFilter | null;
  pendingKeys: Set<string>;
};

const EMPTY_VIEW: EnvironmentView = {
  filter: null,
  pendingKeys: new Set(),
};

export const EnvironmentViewContext = createContext<EnvironmentView>(EMPTY_VIEW);

export function useEnvironmentView(): EnvironmentView {
  return useContext(EnvironmentViewContext);
}
