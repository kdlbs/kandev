"use client";

import { useRef } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { PageShell } from "@/components/page-shell";
import { useQuickChatLauncher } from "@/hooks/use-quick-chat-launcher";

export function WorkspaceHome({ workspaceId }: { workspaceId: string }) {
  const { t } = useTranslation();
  const returnFocusRef = useRef<HTMLButtonElement>(null);
  const openQuickChat = useQuickChatLauncher(workspaceId, "chat", { returnFocusRef });
  return (
    <PageShell
      title=""
      contentTestId="workspace-home"
      className="border-b-0"
      showStatusTrigger={false}
    >
      <div className="flex min-h-full flex-col px-4 py-6 md:items-center">
        <div className="flex grow-[2] basis-0" />
        <div className="mx-auto w-full max-w-2xl text-center">
          <h1 className="mb-6 text-2xl font-medium">{t("settings:workspaceHomeHeading")}</h1>
          <Button
            ref={returnFocusRef}
            onClick={openQuickChat}
            className="min-h-11 cursor-pointer md:min-h-0"
          >
            {t("settings:workspaceHomeStartChat")}
          </Button>
        </div>
        <div className="grow basis-0 md:grow-[3]" />
      </div>
    </PageShell>
  );
}
