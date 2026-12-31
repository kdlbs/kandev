"use client";

import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import type { TFunction } from "i18next";
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@kandev/ui/alert-dialog";
import { Button } from "@kandev/ui/button";
import { listRoutines } from "@/lib/api/domains/office-api";

type RoutineCountState =
  | { status: "loading" }
  | { status: "ready"; count: number }
  | { status: "failed" };

function descriptionText(t: TFunction, state: RoutineCountState): string {
  if (state.status === "loading") return t("common:loadingEllipsis");
  if (state.status === "failed") return t("settings:workspaceAppOfficeTurnOffUnknown");
  if (state.count === 0) return t("settings:workspaceAppOfficeTurnOffNone");
  return t("settings:workspaceAppOfficeTurnOffCount", { count: state.count });
}

export function WorkspaceOfficeTurnOffDialog({
  open,
  workspaceId,
  onOpenChange,
  onConfirm,
}: {
  open: boolean;
  workspaceId: string;
  onOpenChange: (open: boolean) => void;
  onConfirm: () => void;
}) {
  const { t } = useTranslation();
  const [countState, setCountState] = useState<RoutineCountState>({ status: "loading" });

  useEffect(() => {
    if (!open) return;
    let cancelled = false;
    setCountState({ status: "loading" });
    listRoutines(workspaceId, { cache: "no-store" })
      .then(({ routines }) => {
        if (cancelled) return;
        setCountState({
          status: "ready",
          count: routines.filter((routine) => routine.status === "active").length,
        });
      })
      .catch(() => {
        if (!cancelled) setCountState({ status: "failed" });
      });
    return () => {
      cancelled = true;
    };
  }, [open, workspaceId]);

  return (
    <AlertDialog open={open} onOpenChange={onOpenChange}>
      <AlertDialogContent
        data-testid="workspace-office-turn-off-dialog"
        className="w-[calc(100vw-2rem)] sm:max-w-sm"
      >
        <AlertDialogHeader>
          <AlertDialogTitle>{t("settings:workspaceAppOfficeTurnOffTitle")}</AlertDialogTitle>
          <AlertDialogDescription data-testid="workspace-office-turn-off-description">
            {descriptionText(t, countState)}
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel
            className="w-full cursor-pointer sm:w-auto"
            data-testid="workspace-office-turn-off-cancel"
          >
            {t("common:cancel")}
          </AlertDialogCancel>
          <Button
            type="button"
            className="w-full cursor-pointer sm:w-auto"
            data-testid="workspace-office-turn-off-confirm"
            disabled={countState.status === "loading"}
            onClick={onConfirm}
          >
            {t("settings:workspaceAppOfficeTurnOffConfirm")}
          </Button>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}
