"use client";

import { useRef, type ComponentType, type ReactNode } from "react";
import { IconCopy, IconDots, IconExternalLink, IconLoader2, IconUnlink } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import {
  ContextMenu,
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuSeparator,
  ContextMenuTrigger,
} from "@kandev/ui/context-menu";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@kandev/ui/dropdown-menu";
import { useToast } from "@/components/toast-provider";
import { openExternalLink } from "@/lib/desktop/external-links";
import { copyToClipboard } from "@/lib/utils/copy-to-clipboard";

export type ChangeRequestUnlinkAction = {
  run: () => void;
  pending: boolean;
  testId?: string;
};

export type ChangeRequestLink = {
  url?: string;
  /** Provider-specific "Open on …" menu label. */
  openLabel: string;
  actionsLabel: string;
  /** Accessible name of the unlink item, naming the change request. */
  unlinkLabel: string;
};

type MenuParts = {
  Item: ComponentType<React.ComponentProps<typeof DropdownMenuItem>>;
  Separator: ComponentType;
};

const ITEM_CLASS = "cursor-pointer [@media(pointer:coarse)]:min-h-11";

function LinkItems({
  link,
  unlink,
  Item,
  Separator,
}: MenuParts & { link: ChangeRequestLink; unlink?: ChangeRequestUnlinkAction }) {
  const { t } = useTranslation();
  const { toast } = useToast();
  const { url } = link;
  const copy = async (value: string) => {
    if (await copyToClipboard(value)) toast({ description: t("integrations:linkCopied") });
  };
  return (
    <>
      {url ? (
        <>
          <Item
            className={ITEM_CLASS}
            onSelect={() => void openExternalLink(url).catch(() => undefined)}
          >
            <IconExternalLink className="h-3.5 w-3.5" aria-hidden="true" />
            {link.openLabel}
          </Item>
          <Item className={ITEM_CLASS} onSelect={() => void copy(url)}>
            <IconCopy className="h-3.5 w-3.5" aria-hidden="true" />
            {t("integrations:copyLink")}
          </Item>
        </>
      ) : null}
      {url && unlink ? <Separator /> : null}
      {unlink ? (
        <Item
          variant="destructive"
          className={ITEM_CLASS}
          data-testid={unlink.testId}
          aria-label={link.unlinkLabel}
          disabled={unlink.pending}
          onSelect={unlink.run}
        >
          <IconUnlink className="h-3.5 w-3.5" aria-hidden="true" />
          {t("integrations:unlinkFromTask")}
        </Item>
      ) : null}
    </>
  );
}

/** Right-click, long-press and Shift+F10 menu for one linked change request. */
export function ChangeRequestContextMenu({
  link,
  unlink,
  children,
}: {
  link: ChangeRequestLink;
  unlink?: ChangeRequestUnlinkAction;
  children: ReactNode;
}) {
  return (
    <ContextMenu>
      <ContextMenuTrigger asChild>{children}</ContextMenuTrigger>
      <ContextMenuContent className="w-52">
        <LinkItems
          link={link}
          unlink={unlink}
          Item={ContextMenuItem}
          Separator={ContextMenuSeparator}
        />
      </ContextMenuContent>
    </ContextMenu>
  );
}

/** Visible counterpart of the context menu. */
export function ChangeRequestActionsMenu({
  link,
  unlink,
  testId = "pr-popover-menu",
}: {
  link: ChangeRequestLink;
  unlink?: ChangeRequestUnlinkAction;
  testId?: string;
}) {
  // Unlinking runs after the menu has returned focus, so the focus move that
  // follows a successful unlink is not overridden by the closing menu.
  const unlinkSelected = useRef(false);
  const deferredUnlink = unlink && {
    ...unlink,
    run: () => {
      unlinkSelected.current = true;
    },
  };
  if (!link.url && !unlink) return null;
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          type="button"
          variant="ghost"
          size="icon"
          data-testid={testId}
          aria-label={link.actionsLabel}
          className="h-7 w-7 cursor-pointer text-muted-foreground [@media(pointer:coarse)]:min-h-12 [@media(pointer:coarse)]:min-w-12 max-md:min-h-12 max-md:min-w-12"
        >
          {unlink?.pending ? (
            <IconLoader2 className="h-3.5 w-3.5 animate-spin" />
          ) : (
            <IconDots className="h-4 w-4" />
          )}
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent
        align="end"
        className="w-52"
        onCloseAutoFocus={() => {
          if (!unlinkSelected.current) return;
          unlinkSelected.current = false;
          // Radix focuses the trigger after this handler returns.
          queueMicrotask(() => unlink?.run());
        }}
      >
        <LinkItems
          link={link}
          unlink={deferredUnlink}
          Item={DropdownMenuItem}
          Separator={DropdownMenuSeparator}
        />
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
