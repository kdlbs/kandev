"use client";

import { useState } from "react";
import { useTranslation } from "react-i18next";
import { IconArrowsMaximize } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "@kandev/ui/dialog";
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from "@kandev/ui/tooltip";
import Link from "@/components/routing/app-link";
import type { ChatCardSnapshot } from "@/lib/plugins/chat-card";
import { reportCardRuntimeError } from "@/lib/plugins/chat-card-api";
import { getCardOriginChat } from "@/lib/plugins/chat-card-origin";
import { CardUserGestureBoundary } from "@/lib/plugins/card-user-gesture";
import { ChatCardErrorBoundary } from "./chat-card-error-boundary";
import { PluginActionSurfaceProvider } from "./plugin-action-surface";

export type ChatCardExpandProps = {
  snapshot: ChatCardSnapshot;
  onRetry: () => void;
};

/** Desktop-only button that shows a live card in a wide dialog. */
export function ChatCardExpand({ snapshot, onRetry }: ChatCardExpandProps) {
  const { t } = useTranslation("plugins");
  const [open, setOpen] = useState(false);
  const Component = snapshot.component;
  const card = snapshot.card;
  if (snapshot.phase !== "live" || !card || !Component) return null;
  const label = t("chatCardOpenLarger");
  const originChat = getCardOriginChat(snapshot);
  return (
    <>
      <TooltipProvider delayDuration={0}>
        <Tooltip>
          <TooltipTrigger asChild>
            <Button
              type="button"
              variant="ghost"
              size="icon-sm"
              aria-label={label}
              className="shrink-0 text-muted-foreground"
              onClick={() => setOpen(true)}
            >
              <IconArrowsMaximize className="h-4 w-4" aria-hidden="true" />
            </Button>
          </TooltipTrigger>
          <TooltipContent>{label}</TooltipContent>
        </Tooltip>
      </TooltipProvider>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent
          data-testid="chat-card-expand-dialog"
          className="max-h-[85vh] overflow-y-auto sm:max-w-5xl"
        >
          <DialogHeader>
            <DialogTitle>{snapshot.title ?? card.title}</DialogTitle>
          </DialogHeader>
          <div className="min-w-0 [&_[data-testid='tasks-frame-scroll']]:max-h-none [&_[data-testid='tasks-frame-scroll']]:overflow-visible">
            <ChatCardErrorBoundary
              resetKey={card.digest}
              onError={(error) => {
                const workspaceId = snapshot.workspaceId;
                const id = snapshot.id;
                if (!workspaceId || !id) return;
                void reportCardRuntimeError({
                  workspaceId,
                  id,
                  digest: card.digest,
                  name: error.name,
                  message: error.message,
                });
              }}
              fallback={(reset) => (
                <div className="flex flex-col items-start gap-3">
                  <p role="alert" className="text-sm text-muted-foreground">
                    {t("chatCardFailed")}
                  </p>
                  <div className="flex flex-wrap items-center gap-2">
                    <Button
                      type="button"
                      variant="outline"
                      onClick={() => {
                        reset();
                        onRetry();
                      }}
                    >
                      {t("chatCardTryAgain")}
                    </Button>
                    {originChat && !originChat.gone ? (
                      <Button asChild variant="outline">
                        <Link href={originChat.href}>{t("chatCardOpenChat")}</Link>
                      </Button>
                    ) : null}
                  </div>
                  {originChat?.gone ? (
                    <p role="status" className="text-sm text-muted-foreground">
                      {t("chatCardSendChatGone")}
                    </p>
                  ) : null}
                </div>
              )}
            >
              <PluginActionSurfaceProvider value={{ surface: "composer", presentation: "desktop" }}>
                <CardUserGestureBoundary>
                  <Component />
                </CardUserGestureBoundary>
              </PluginActionSurfaceProvider>
            </ChatCardErrorBoundary>
          </div>
        </DialogContent>
      </Dialog>
    </>
  );
}
