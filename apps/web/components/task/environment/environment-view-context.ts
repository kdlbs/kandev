import { createContext, useContext } from "react";
import type { EnvironmentFilter } from "./environment-filter";

/** Panel-wide view state that every group reads to filter and mark its rows. */
export type EnvironmentView = {
  filter: EnvironmentFilter | null;
  /** Keys whose rows are reset-needed. */
  pendingKeys: Set<string>;
  /** Stored secrets whose value changed behind a reset-needed key. */
  pendingSecretIds: Set<string>;
};

const EMPTY_VIEW: EnvironmentView = {
  filter: null,
  pendingKeys: new Set(),
  pendingSecretIds: new Set(),
};

export const EnvironmentViewContext = createContext<EnvironmentView>(EMPTY_VIEW);

export function useEnvironmentView(): EnvironmentView {
  return useContext(EnvironmentViewContext);
}
