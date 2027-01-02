"use client";

import { DropdownMenuItem } from "@kandev/ui/dropdown-menu";
import { useTranslation } from "react-i18next";
import Link from "@/components/routing/app-link";
import type { CardOriginChat } from "@/lib/plugins/chat-card-origin";

export function OpenChatMenuItem({
  originChat,
  disabled,
  className,
}: {
  originChat: CardOriginChat | null;
  disabled: boolean;
  className: string;
}) {
  const { t } = useTranslation("plugins");
  if (!originChat) return null;
  if (disabled || originChat.gone) {
    return (
      <DropdownMenuItem className={className} disabled>
        {t("chatCardOpenChat")}
      </DropdownMenuItem>
    );
  }
  return (
    <DropdownMenuItem asChild className={className}>
      <Link href={originChat.href}>{t("chatCardOpenChat")}</Link>
    </DropdownMenuItem>
  );
}
