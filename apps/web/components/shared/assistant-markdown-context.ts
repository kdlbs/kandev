import { createContext } from "react";

export type AssistantSandboxTarget = {
  path: string;
  repo?: string;
};

export type AssistantMarkdownContextValue = {
  resolveSandboxTarget: (sandboxUri: string) => AssistantSandboxTarget | null;
  pending: boolean;
};

/** Turn-local published sandbox names for assistant Markdown replies. */
export const AssistantMarkdownContext = createContext<AssistantMarkdownContextValue | null>(null);
