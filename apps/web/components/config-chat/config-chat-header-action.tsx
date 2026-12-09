"use client";

import { createContext, useContext } from "react";

export type ConfigChatHeaderActionContextValue = {
  /** Mount point rendered by the Settings header on phones. */
  headerActionHost: HTMLElement | null;
  setHeaderActionHost: (element: HTMLElement | null) => void;
};

export const ConfigChatHeaderActionContext =
  createContext<ConfigChatHeaderActionContextValue | null>(null);

export function useConfigChatHeaderAction(): ConfigChatHeaderActionContextValue | null {
  return useContext(ConfigChatHeaderActionContext);
}
