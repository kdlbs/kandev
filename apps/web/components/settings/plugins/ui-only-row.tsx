import { useRef, useState } from "react";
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
  cancelUI,
  refreshUI,
  retireUI,
  tryUI,
  useUIInventory,
  type InstalledUI,
  type Descriptor,
} from "@/lib/plugins/ui-only";

type ReviewChoice = Descriptor | "remove";
type RetireAction = "disable" | "discard" | "remove";

export function UIOnlyRow({ item }: { item: InstalledUI }) {
  const { t } = useTranslation();
  const { status } = useUIInventory();
  const [selection, select] = useState<{ record: InstalledUI; choice: ReviewChoice }>();
  const trigger = useRef<HTMLButtonElement>(null);
  const review = (choice: ReviewChoice, button: HTMLButtonElement) => {
    trigger.current = button;
    select({ record: item, choice });
  };
  const [error, setError] = useState(false);
  const [busy, setBusy] = useState(false);
  const state = status[item.ID];
  const retire = async (action: RetireAction) => {
    setBusy(true);
    setError(false);
    try {
      await retireUI(item, action);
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
  const confirm = () => {
    if (!selection) return;
    select(undefined);
    if (selection.record.Revision !== item.Revision) {
      setError(true);
      return;
    }
    setError(false);
    if (selection.choice === "remove") void retire("remove");
    else void tryUI(selection.record, selection.choice);
  };

  return (
    <section className="min-w-0 space-y-2 py-4 text-sm" data-testid={`ui-only-${item.ID}`}>
      <h3 className="font-medium break-all">{item.ID}</h3>
      {item.Current && (
        <p>
          {t(item.Enabled ? "plugins:uiActive" : "plugins:uiDisabled", {
            version: item.Current.Version,
          })}
        </p>
      )}
      {item.Pending && <p>{t("plugins:uiPending", { version: item.Pending.Version })}</p>}
      <p role="status">
        {error || item.Repair
          ? t("plugins:uiRepair")
          : state &&
            t(
              (
                {
                  trying: "plugins:uiTrying",
                  loading: "plugins:uiTrying",
                  failed: "plugins:uiFailed",
                  loaded: "plugins:uiLoaded",
                } as const
              )[state],
            )}
      </p>
      {item.Installation &&
        (state === "trying" ? (
          <Button variant="outline" onClick={() => cancelUI(item.ID)}>
            {t("plugins:cancel")}
          </Button>
        ) : (
          <UIOnlyActions
            item={item}
            busy={busy}
            failed={state === "failed"}
            review={review}
            retire={retire}
          />
        ))}
      <UIReviewDialog
        id={item.ID}
        review={selection?.choice}
        close={() => select(undefined)}
        confirm={confirm}
        restoreFocus={() => {
          if (!trigger.current?.isConnected) return false;
          trigger.current.focus();
          return true;
        }}
      />
    </section>
  );
}

function UIOnlyActions({
  item,
  busy,
  failed,
  review,
  retire,
}: {
  item: InstalledUI;
  busy: boolean;
  failed: boolean;
  review: (choice: ReviewChoice, button: HTMLButtonElement) => void;
  retire: (action: RetireAction) => Promise<void>;
}) {
  const { t } = useTranslation();
  const { blocked } = useUIInventory();
  const target = item.Pending ?? (!item.Enabled ? item.Current : undefined);
  const previous = item.Previous;
  const canReview = !blocked && !item.Removing;
  return (
    <div className="flex flex-wrap gap-2">
      {canReview && target && (
        <Button disabled={busy} onClick={(event) => review(target, event.currentTarget)}>
          {t("plugins:uiReview")}
        </Button>
      )}
      {canReview && !item.Pending && previous && (
        <Button
          variant="outline"
          disabled={busy}
          onClick={(event) => review(previous, event.currentTarget)}
        >
          {t("plugins:uiRollback")}
        </Button>
      )}
      {item.Enabled && !item.Pending && failed && (
        <Button variant="outline" onClick={() => void refreshUI()}>
          {t("plugins:retry")}
        </Button>
      )}
      {item.Pending && !item.Removing && (
        <Button variant="outline" disabled={busy} onClick={() => void retire("discard")}>
          {t("plugins:uiDiscard")}
        </Button>
      )}
      {item.Enabled && (
        <Button variant="outline" disabled={busy} onClick={() => void retire("disable")}>
          {t("plugins:disable")}
        </Button>
      )}
      <Button
        variant="outline"
        disabled={busy}
        onClick={(event) => review("remove", event.currentTarget)}
      >
        {t("plugins:uninstall")}
      </Button>
    </div>
  );
}

function UIReviewDialog({
  id,
  review,
  close,
  confirm,
  restoreFocus,
}: {
  id: string;
  review?: ReviewChoice;
  close: () => void;
  confirm: () => void;
  restoreFocus: () => boolean;
}) {
  const { t } = useTranslation();
  return (
    <Dialog
      open={!!review}
      onOpenChange={(open) => {
        if (!open) close();
      }}
    >
      <DialogContent
        className="max-h-[90dvh] overflow-y-auto"
        onCloseAutoFocus={(event) => {
          if (restoreFocus()) event.preventDefault();
        }}
      >
        <DialogHeader>
          <DialogTitle className="break-all">
            {id} {review && review !== "remove" && review.Version}
          </DialogTitle>
          <DialogDescription>
            {t(review === "remove" ? "plugins:uiRemove" : "plugins:uiWarning")}
          </DialogDescription>
        </DialogHeader>
        {review && review !== "remove" && (
          <div className="min-w-0 space-y-2 text-sm">
            <p className="break-all">
              {t("plugins:source")} {review.Source}
            </p>
            <code className="block break-all">
              {t("plugins:uiDigest", { digest: review.Digest })}
            </code>
          </div>
        )}
        <DialogFooter>
          <Button variant="outline" onClick={close}>
            {t("plugins:cancel")}
          </Button>
          <Button variant={review === "remove" ? "destructive" : "default"} onClick={confirm}>
            {t(review === "remove" ? "plugins:uninstall" : "plugins:uiTrust")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
