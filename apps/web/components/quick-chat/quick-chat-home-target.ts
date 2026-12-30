import { createContext } from "react";

export type QuickChatHomeTarget = { workspaceId: string; element: HTMLElement };

export const QuickChatHomeTargetContext = createContext<
  React.Dispatch<React.SetStateAction<QuickChatHomeTarget | null>>
>(() => {});
