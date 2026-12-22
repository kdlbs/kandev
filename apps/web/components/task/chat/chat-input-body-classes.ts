import { DEFAULT_CHAT_INPUT_HEIGHT } from "@/hooks/use-resizable-input";
import { cn } from "@/lib/utils";
import type { CSSProperties } from "react";

type ChatInputBodyClassArgs = {
  compact: boolean;
  hasGlow: boolean;
  keyboardDocked: boolean;
  needsRecovery: boolean;
  isStarting: boolean;
  isAgentBusy: boolean;
  planModeEnabled: boolean;
  hasClarification: boolean;
  showRequestChangesTooltip: boolean;
  hasPendingComments: boolean;
  isDragging: boolean;
};

function chatInputStatusClasses(args: ChatInputBodyClassArgs): string | undefined {
  if (args.compact) return args.planModeEnabled ? "border-violet-400/50" : undefined;
  if (args.isStarting && !args.isAgentBusy) return "chat-input-starting";
  if (args.isAgentBusy && args.planModeEnabled) return "chat-input-running-plan";
  if (args.isAgentBusy) return "chat-input-running";
  if (args.planModeEnabled) return "border-violet-400/50";
  return undefined;
}

export function getChatInputBodyClasses(args: ChatInputBodyClassArgs) {
  return {
    root: cn(
      "relative",
      { isolate: args.hasGlow },
      args.keyboardDocked && "flex min-h-0 flex-1 flex-col",
    ),
    surface: cn(
      "flex flex-col overflow-hidden border rounded",
      args.compact && "rounded-[1rem] focus-within:ring-1 focus-within:ring-ring",
      args.keyboardDocked && "min-h-0 flex-1",
      "bg-background border-border",
      chatInputStatusClasses(args),
      args.needsRecovery && "opacity-40 pointer-events-none border-red-500/30",
      args.hasClarification && "border-sky-400/50",
      args.showRequestChangesTooltip && "animate-pulse border-orange-500",
      args.hasPendingComments && "border-amber-500/50",
      args.isDragging && "border-primary ring-1 ring-primary/30",
    ),
  };
}

export function getChatInputEditorShellStyle(args: {
  height: CSSProperties["height"];
  compact: boolean;
  keyboardDocked: boolean;
}): CSSProperties {
  if (args.keyboardDocked) return { minHeight: DEFAULT_CHAT_INPUT_HEIGHT };
  if (args.compact) return { minHeight: args.height };
  return { height: args.height };
}
