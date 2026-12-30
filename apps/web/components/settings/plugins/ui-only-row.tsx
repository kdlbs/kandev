import { useRef, useState, type MouseEvent, type RefObject } from "react";
import { IconDots, IconLoader2 } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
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
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@kandev/ui/dropdown-menu";
import { Switch } from "@kandev/ui/switch";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import {
  cancelUI,
  refreshUI,
  retireUI,
  tryUI,
  useUIInventory,
  type InstalledUI,
  type Descriptor,
  type UILoadStatus,
} from "@/lib/plugins/ui-only";
import { PluginStatusBadge } from "./plugin-status-badge";
import { PluginUninstallConfirmation } from "./uninstall-plugin-dialog";

type Choice = Descriptor | "remove";
type RetireAction = "disable" | "discard" | "remove";

function useUIActions(item: InstalledUI) {
  const [selection, select] = useState<{ record: InstalledUI; choice: Choice }>();
  const trigger = useRef<HTMLButtonElement>(null);
  const menu = useRef<HTMLButtonElement>(null);
  const [error, setError] = useState(false);
  const [busy, setBusy] = useState(false);
  const request = (choice: Choice, anchor: HTMLButtonElement | null) => {
    trigger.current = anchor;
    select({ record: item, choice });
  };
  const retire = async (action: RetireAction, record = item) => {
    setBusy(true);
    setError(false);
    try {
      await retireUI(record, action);
      if (action === "remove") {
        const heading = document.getElementById("installed-plugins-heading");
        if (heading) {
          heading.tabIndex = -1;
          heading.focus();
        }
      }
    } catch {
      setError(true);
    } finally {
      setBusy(false);
    }
  };

  const refresh = () => {
    setError(false);
    void refreshUI();
  };

  const confirm = () => {
    if (!selection) return;
    select(undefined);
    if (
      selection.record.Revision !== item.Revision ||
      selection.record.Installation !== item.Installation
    ) {
      setError(true);
      return;
    }
    setError(false);
    if (selection.choice === "remove") return retire("remove", selection.record);
    void tryUI(selection.record, selection.choice);
  };

  return { selection, select, trigger, menu, error, busy, request, retire, refresh, confirm };
}

export function UIOnlyRow({ item }: { item: InstalledUI }) {
  const { t } = useTranslation();
  const { status, blocked } = useUIInventory();
  const { isFinePointer } = useResponsiveBreakpoint();
  const action = useUIActions(item);
  const state = status[item.ID];
  const version = item.Current ?? item.Pending;
  const name = version?.DisplayName || item.ID;
  const retry = failedVersion(item, state);
  const review = action.selection?.choice;

  return (
    <section
      className="group relative grid min-w-0 gap-x-3 gap-y-2 px-3 py-4 transition-colors hover:bg-muted/40 md:grid-cols-[minmax(0,1fr)_auto] md:items-start md:gap-y-1"
      data-testid={`ui-only-${item.ID}`}
    >
      <UIOnlyIdentity item={item} name={name} version={version?.Version} paused={blocked} />
      <UIOnlyMessage
        item={item}
        state={state}
        failed={!!retry}
        error={action.error}
        reviewing={!!review && review !== "remove"}
        paused={blocked}
      />
      <UIOnlyActions
        item={item}
        state={state}
        retry={retry}
        locked={blocked || action.busy || item.Removing}
        busy={action.busy}
        refresh={action.refresh}
        repair={action.error || !!item.Repair}
        menu={action.menu}
        request={action.request}
        retire={action.retire}
      />
      <UIReviewDialog
        item={item}
        review={review === "remove" ? undefined : review}
        close={() => action.select(undefined)}
        confirm={action.confirm}
        trigger={action.trigger}
      />
      <div className="relative col-span-full empty:hidden">
        <PluginUninstallConfirmation
          target={{ id: item.ID, display_name: name }}
          description={t("plugins:uiRemove", { name })}
          open={review === "remove"}
          isFinePointer={isFinePointer}
          anchorRef={action.menu}
          onOpenChange={(open) => {
            if (!open) action.select(undefined);
          }}
          onCancel={() => action.select(undefined)}
          onConfirm={action.confirm}
        />
      </div>
    </section>
  );
}

function failedVersion(item: InstalledUI, state?: UILoadStatus) {
  if (state?.phase !== "failed") return;
  return [item.Pending, item.Current, item.Previous].find(
    (entry) => entry?.Digest === state.digest,
  );
}

function pluginStatus(item: InstalledUI, paused: boolean) {
  if (paused) return "paused";
  if (item.Repair) return "error";
  if (item.Enabled) return "active";
  return item.Current ? "disabled" : "registered";
}

function UIOnlyIdentity({
  item,
  name,
  version,
  paused,
}: {
  item: InstalledUI;
  name: string;
  version?: string;
  paused: boolean;
}) {
  const { t } = useTranslation();
  return (
    <div className="min-w-0 space-y-1 md:col-start-1 md:row-start-1">
      <div className="flex min-h-7 min-w-0 items-center gap-2">
        <h3 className="min-w-0 truncate text-sm font-medium text-foreground" title={name}>
          {name}
        </h3>
        <PluginStatusBadge status={pluginStatus(item, paused)} />
      </div>
      <div className="flex flex-wrap items-center gap-1 text-xs text-muted-foreground">
        {version && (
          <>
            <span className="font-mono">{version}</span>
            <span aria-hidden>·</span>
          </>
        )}
        <span>{t("plugins:uiOnly")}</span>
      </div>
    </div>
  );
}

function errorMessage(
  t: ReturnType<typeof useTranslation>["t"],
  item: InstalledUI,
  state?: UILoadStatus,
  failed?: boolean,
  error?: boolean,
) {
  if (error || item.Repair) return t("plugins:uiRepair");
  if (!failed) return;
  if (item.Enabled && item.Current && state?.digest !== item.Current.Digest) {
    return t("plugins:uiFailedRetained", {
      version: state?.version,
      current: item.Current.Version,
    });
  }
  return t("plugins:uiFailed", { version: state?.version });
}

function UIOnlyMessage({
  item,
  state,
  failed,
  error,
  reviewing,
  paused,
}: {
  item: InstalledUI;
  state?: UILoadStatus;
  failed: boolean;
  error: boolean;
  reviewing: boolean;
  paused: boolean;
}) {
  const { t } = useTranslation();
  if (paused) {
    return item.Installation ? (
      <p className="text-xs text-muted-foreground md:col-start-1">
        {t("plugins:uiPausedUninstall")}
      </p>
    ) : null;
  }
  const message = errorMessage(t, item, state, failed, error);
  if (message) {
    return (
      <p
        role="alert"
        className="min-w-0 rounded-md border border-destructive/30 bg-destructive/5 px-3 py-2 text-xs text-destructive wrap-anywhere md:col-span-2"
      >
        {message}
      </p>
    );
  }
  if (state?.phase === "trying" || state?.phase === "loading") {
    return (
      <p
        role="status"
        className="flex min-w-0 items-center gap-1 text-xs text-muted-foreground md:col-start-1"
      >
        <IconLoader2 aria-hidden className="size-3 shrink-0 motion-safe:animate-spin" />
        {t("plugins:uiTrying", { version: state.version })}
      </p>
    );
  }
  return (
    <>
      {(item.Pending || reviewing) && (
        <p className="min-w-0 text-xs text-muted-foreground wrap-anywhere md:col-start-1">
          {item.Current && item.Pending
            ? t("plugins:uiPendingUpdate", { version: item.Pending.Version })
            : t("plugins:uiPending")}
        </p>
      )}
      <span role="status" className="sr-only">
        {state?.phase === "loaded" && t("plugins:uiLoaded")}
      </span>
    </>
  );
}

type ActionProps = {
  item: InstalledUI;
  state?: UILoadStatus;
  retry?: Descriptor;
  locked: boolean;
  busy: boolean;
  refresh: () => void;
  repair: boolean;
  menu: RefObject<HTMLButtonElement | null>;
  request: (choice: Choice, anchor: HTMLButtonElement | null) => void;
  retire: (action: RetireAction) => Promise<void>;
};

function actionLabel(item: InstalledUI, trying: boolean, locked: boolean, canTryAgain: boolean) {
  if (locked) return;
  if (trying) return "plugins:cancel";
  if (canTryAgain) return "plugins:retry";
  if (item.Pending) return item.Current ? "plugins:uiReviewUpdate" : "plugins:uiReview";
}

function reviewTarget(item: InstalledUI, retry?: Descriptor) {
  const target = item.Pending ?? (!item.Enabled ? item.Current : undefined);
  if (!retry) return target;
  if (target?.Digest === retry.Digest || item.Previous?.Digest === retry.Digest) return retry;
}

function UIOnlyActions({
  item,
  state,
  retry,
  locked,
  busy,
  refresh,
  repair,
  menu,
  request,
  retire,
}: ActionProps) {
  const { t } = useTranslation();
  const toggle = useRef<HTMLButtonElement>(null);
  const target = item.Pending ?? (!item.Enabled ? item.Current : undefined);
  const previous = !item.Pending ? item.Previous : undefined;
  const trying = state?.phase === "trying";
  const label = actionLabel(item, trying, locked, repair || !!retry);
  const clickReview = (event: MouseEvent<HTMLButtonElement>) => {
    if (trying) {
      cancelUI(item.ID);
      return;
    }
    const choice = reviewTarget(item, retry);
    if (choice) request(choice, event.currentTarget);
    else refresh();
  };

  return (
    <div className="flex min-w-0 flex-wrap items-center justify-between gap-2 md:col-start-2 md:row-start-1">
      {label && (
        <Button
          variant="outline"
          size="sm"
          className="phone-action h-auto min-h-7 min-w-0 whitespace-normal"
          onClick={clickReview}
        >
          {t(label)}
        </Button>
      )}
      {item.Installation && (
        <div className="ml-auto flex shrink-0 items-center gap-4">
          <Switch
            ref={toggle}
            checked={item.Enabled}
            disabled={locked || trying || (!item.Enabled && !target)}
            aria-label={t("plugins:uiEnabled", {
              name: (item.Current ?? item.Pending)?.DisplayName || item.ID,
            })}
            onCheckedChange={(enabled) => {
              if (enabled && target) request(target, toggle.current);
              else if (!enabled) void retire("disable");
            }}
            className="after:-inset-x-2 after:-inset-y-3.5 md:after:-inset-y-2"
          />
          <UIOnlyMenu
            item={item}
            previous={previous}
            locked={locked || trying}
            busy={busy}
            menu={menu}
            request={request}
            retire={retire}
          />
        </div>
      )}
    </div>
  );
}

function UIOnlyMenu({
  item,
  previous,
  locked,
  busy,
  menu,
  request,
  retire,
}: Pick<ActionProps, "item" | "busy" | "menu" | "request" | "retire"> & {
  previous?: Descriptor;
  locked: boolean;
}) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const nextChoice = useRef<Choice | "discard" | null>(null);
  return (
    <DropdownMenu open={open} onOpenChange={setOpen}>
      <DropdownMenuTrigger asChild>
        <Button
          ref={menu}
          disabled={busy}
          variant="ghost"
          size="icon"
          aria-label={t("plugins:uiMore")}
          onPointerDown={(event) => event.preventDefault()}
          onClick={() => setOpen((current) => !current)}
        >
          <IconDots aria-hidden className="size-4" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent
        align="end"
        className="w-max max-w-[calc(100vw-2rem)]"
        onCloseAutoFocus={(event) => {
          const choice = nextChoice.current;
          nextChoice.current = null;
          if (!choice || !menu.current?.isConnected) return;
          event.preventDefault();
          menu.current.focus({ preventScroll: true });
          if (choice === "discard") void retire("discard");
          else request(choice, menu.current);
        }}
      >
        {!locked && previous && (
          <DropdownMenuItem
            onSelect={() => {
              nextChoice.current = previous;
            }}
          >
            {t("plugins:uiRollback", { version: previous.Version })}
          </DropdownMenuItem>
        )}
        {item.Pending && !locked && (
          <DropdownMenuItem
            onSelect={() => {
              nextChoice.current = "discard";
            }}
          >
            {t("plugins:uiDiscard")}
          </DropdownMenuItem>
        )}
        <DropdownMenuItem
          variant="destructive"
          onSelect={() => {
            nextChoice.current = "remove";
          }}
        >
          {t("plugins:uninstall")}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

function reviewTitle(item: InstalledUI, review: Descriptor) {
  if (review.Digest === item.Previous?.Digest && !item.Pending) return "plugins:uiGoBackTitle";
  if (item.Current && review.Digest !== item.Current.Digest) return "plugins:uiUpdateTitle";
  return "plugins:uiRunTitle";
}

function reviewSource(t: ReturnType<typeof useTranslation>["t"], source?: string) {
  if (source === "upload") return t("plugins:uiSourceUpload");
  if (source === "drop") return t("plugins:uiSourceDrop");
  if (source) return t("plugins:uiSourceDownload", { host: source });
  return t("plugins:uiSourceUnknown");
}

function UIReviewDialog({
  item,
  review,
  close,
  confirm,
  trigger,
}: {
  item: InstalledUI;
  review?: Descriptor;
  close: () => void;
  confirm: () => void;
  trigger: RefObject<HTMLButtonElement | null>;
}) {
  const { t } = useTranslation();
  if (!review) return null;
  const title = reviewTitle(item, review);
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) close();
      }}
    >
      <DialogContent
        className="max-h-[90dvh] overflow-y-auto"
        onCloseAutoFocus={(event) => {
          if (trigger.current?.isConnected) {
            trigger.current.focus();
            event.preventDefault();
          }
        }}
      >
        <DialogHeader>
          <DialogTitle className="wrap-anywhere">
            {t(title, { name: review.DisplayName || item.ID, version: review.Version })}
          </DialogTitle>
          <DialogDescription>{t("plugins:uiWarning")}</DialogDescription>
        </DialogHeader>
        <dl className="grid min-w-0 gap-2 text-xs sm:grid-cols-[auto_minmax(0,1fr)]">
          <dt className="font-medium">{t("plugins:source")}</dt>
          <dd className="text-muted-foreground wrap-anywhere">{reviewSource(t, review.Source)}</dd>
          <dt className="font-medium">{t("plugins:uiDigest")}</dt>
          <dd>
            <code className="font-mono text-xs break-all text-muted-foreground">
              {review.Digest}
            </code>
          </dd>
        </dl>
        <DialogFooter>
          <Button variant="outline" onClick={close}>
            {t("plugins:cancel")}
          </Button>
          <Button onClick={confirm}>{t("plugins:uiTrust")}</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
