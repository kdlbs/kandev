"use client";

import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@kandev/ui/dialog";
import type { MarketplaceEntry } from "@/lib/types/plugins";

export function useMarketplacePackageReview() {
  const [entry, setEntry] = useState<MarketplaceEntry | null>(null);
  const pending = useRef<((approved: boolean) => void) | null>(null);
  useEffect(() => () => pending.current?.(false), []);

  const review = (selection: MarketplaceEntry) => {
    if (pending.current) return Promise.resolve(false);
    return new Promise<boolean>((resolve) => {
      pending.current = resolve;
      setEntry(selection);
    });
  };
  const finish = (approved: boolean) => {
    const resolve = pending.current;
    pending.current = null;
    setEntry(null);
    resolve?.(approved);
  };
  return { entry, review, finish };
}

export function MarketplacePackageReview({
  entry,
  finish,
}: {
  entry: MarketplaceEntry | null;
  finish: (approved: boolean) => void;
}) {
  const { t } = useTranslation();
  return (
    <Dialog
      open={entry !== null}
      onOpenChange={(open) => {
        if (!open) finish(false);
      }}
    >
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t("plugins:nativeReviewApproval")}</DialogTitle>
          <DialogDescription>{t("plugins:nativeApprovalWarning")}</DialogDescription>
        </DialogHeader>
        {entry && (
          <div className="space-y-1">
            <p className="break-all text-sm">
              {entry.name} · {entry.version} · {entry.source_name}
            </p>
            <code className="break-all text-xs">
              {t("plugins:nativePackageDigest", { digest: entry.package_sha256 })}
            </code>
          </div>
        )}
        <DialogFooter>
          <Button
            type="button"
            variant="outline"
            className="max-md:min-h-11"
            onClick={() => finish(false)}
          >
            {t("common:cancel")}
          </Button>
          <Button type="button" className="max-md:min-h-11" onClick={() => finish(true)}>
            {t("plugins:install")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
