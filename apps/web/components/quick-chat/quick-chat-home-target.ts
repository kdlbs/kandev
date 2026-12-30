import type { QuickChatHomeSetup } from "./quick-chat-home-setup";
import { createContext } from "react";

export type QuickChatHomeTarget = {
  workspaceId: string;
  element: HTMLElement;
  Setup: typeof QuickChatHomeSetup;
};

export const QuickChatHomeTargetContext = createContext<
  React.Dispatch<React.SetStateAction<QuickChatHomeTarget | null>>
>(() => {});
