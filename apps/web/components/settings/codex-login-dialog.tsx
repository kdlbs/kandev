import { useState } from "react";
import { useTranslation } from "react-i18next";
import { IconCheck, IconCopy, IconExternalLink, IconLoader2 } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
  DialogFooter,
} from "@kandev/ui/dialog";
import {
  Drawer,
  DrawerContent,
  DrawerHeader,
  DrawerTitle,
  DrawerDescription,
  DrawerFooter,
} from "@kandev/ui/drawer";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { openExternalLink } from "@/lib/desktop/external-links";
import { copyToClipboard } from "@/lib/utils/copy-to-clipboard";
import { useCodexLogin } from "./use-codex-login";

type Props = {
  agent: string;
  revision: string;
  onClose: () => void;
  onSuccess: () => Promise<void>;
  onTerminal: () => void;
  onCloseAutoFocus: (event: Event) => void;
};

function UserCode({ code }: { code: string }) {
  const { t } = useTranslation();
  const [copied, setCopied] = useState(false);
  return (
    <div className="flex items-center justify-between gap-2 rounded-md border bg-muted/40 py-1 px-3">
      <code className="select-all break-all text-lg tracking-wide font-semibold">{code}</code>
      <Button
        type="button"
        size="icon"
        variant="ghost"
        aria-label={copied ? t("agents:copied") : t("agents:copyToClipboard")}
        onClick={() => void copyToClipboard(code).then(setCopied)}
      >
        {copied ? <IconCheck /> : <IconCopy />}
      </Button>
    </div>
  );
}

type Flow = ReturnType<typeof useCodexLogin>;
function Interaction({ flow, onTerminal }: { flow: Flow; onTerminal: () => void }) {
  const { t } = useTranslation();
  const { login, method, restart } = flow;
  const waiting = login.state === "waiting";
  const pending = waiting || login.state === "starting" || login.state === "verifying";
  const labels = {
    starting: t("agents:antigravityLoginStarting"),
    waiting: t("agents:codexWaiting"),
    verifying: t("agents:hostSetupChecking"),
    succeeded: t("agents:hostSetupChecking"),
    expired: t("agents:antigravityLoginExpired"),
    cancelled: t("agents:antigravityLoginCancelled"),
    unsupported: t("agents:codexUnsupported"),
    busy: t("agents:codexBusy"),
    failed: method === "device" ? t("agents:codexDeviceFailure") : t("agents:hostSetupCheckFailed"),
  };
  return (
    <div className="flex min-w-0 flex-col gap-3 text-sm">
      {waiting && login.code && (
        <>
          <p>{t("agents:codexEnterCode")}</p>
          <UserCode code={login.code} />
        </>
      )}
      {waiting && login.url && (
        <Button
          type="button"
          className="md:self-start"
          onClick={() => void openExternalLink(login.url!).catch(() => undefined)}
        >
          {t("agents:codexOpen")}
          <IconExternalLink />
        </Button>
      )}
      <p role="status" className="flex items-center gap-2 text-muted-foreground">
        {pending && <IconLoader2 aria-hidden className="size-4 shrink-0 animate-spin" />}
        {labels[login.state]}
      </p>
      {!pending && login.state !== "unsupported" && (
        <Button type="button" onClick={() => void restart(method)}>
          {t("agents:retry")}
        </Button>
      )}
      {(login.state === "unsupported" || login.state === "failed") && (
        <Button type="button" variant="outline" onClick={onTerminal}>
          {t("agents:codexTerminal")}
        </Button>
      )}
    </div>
  );
}

export function CodexLoginDialog(props: Props) {
  const { t } = useTranslation();
  const { isMobile } = useResponsiveBreakpoint();
  const flow = useCodexLogin(props);
  const { login, method, restart } = flow;
  const title = t("agents:codexSignIn");
  const description = t("agents:codexTarget");
  const body = <Interaction flow={flow} onTerminal={props.onTerminal} />;
  const actions = (
    <>
      {["waiting", "expired", "failed", "unsupported"].includes(login.state) && (
        <Button
          type="button"
          variant="ghost"
          className="h-auto whitespace-normal md:mr-auto"
          onClick={() => void restart(method === "browser" ? "device" : "browser")}
        >
          {method === "browser" ? t("agents:codexUseCode") : t("agents:codexUseBrowser")}
        </Button>
      )}
      <Button type="button" variant="outline" onClick={props.onClose}>
        {t("common:cancel")}
      </Button>
    </>
  );
  const close = (open: boolean) => {
    if (!open) props.onClose();
  };
  if (isMobile)
    return (
      <Drawer open onOpenChange={close}>
        <DrawerContent
          className="max-h-[92dvh] [&_button]:min-h-11 [&_button]:whitespace-normal"
          onCloseAutoFocus={props.onCloseAutoFocus}
        >
          <DrawerHeader className="text-left">
            <DrawerTitle>{title}</DrawerTitle>
            <DrawerDescription>{description}</DrawerDescription>
          </DrawerHeader>
          <div className="overflow-y-auto px-4">{body}</div>
          <DrawerFooter className="pb-[max(1rem,env(safe-area-inset-bottom))]">
            {actions}
          </DrawerFooter>
        </DrawerContent>
      </Drawer>
    );
  return (
    <Dialog open onOpenChange={close}>
      <DialogContent className="sm:max-w-md" onCloseAutoFocus={props.onCloseAutoFocus}>
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
          <DialogDescription>{description}</DialogDescription>
        </DialogHeader>
        {body}
        <DialogFooter>{actions}</DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
