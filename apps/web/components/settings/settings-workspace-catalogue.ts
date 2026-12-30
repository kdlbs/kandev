import { createContext } from "react";

export type SettingsWorkspaceCatalogueStatus = "loading" | "ready" | "error";

export const SettingsWorkspaceCatalogue = createContext<{
  status: SettingsWorkspaceCatalogueStatus;
  retry: () => void;
}>({
  status: "loading",
  retry: () => undefined,
});
