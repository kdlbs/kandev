"use client";

import type { RefObject } from "react";
import { useTranslation } from "react-i18next";
import { SettingsDialog } from "@/components/settings/settings-dialog";

type ReviewSurfaceProps = {
  open: boolean;
  hasOutcome: boolean;
  titleRef: RefObject<HTMLHeadingElement | null>;
  onOpenChange: (open: boolean) => void;
  onCancel: () => void;
  children: React.ReactNode;
};

function ReviewTitle({
  hasOutcome,
  titleRef,
}: Pick<ReviewSurfaceProps, "hasOutcome" | "titleRef">) {
  const { t } = useTranslation();
  return (
    <span
      ref={titleRef as unknown as React.Ref<HTMLSpanElement>}
      tabIndex={-1}
      className="outline-none"
      data-testid="storage-review-title"
    >
      {t(hasOutcome ? "system:storageReviewResultTitle" : "system:storageReviewTitle")}
    </span>
  );
}

function ReviewSurface({
  id,
  open,
  hasOutcome,
  titleRef,
  onOpenChange,
  children,
}: ReviewSurfaceProps & { id: "storage-review-drawer" | "storage-review-dialog" }) {
  const { t } = useTranslation();
  return (
    <SettingsDialog
      open={open}
      onOpenChange={(next) => {
        if (!next) onOpenChange(false);
      }}
      title={<ReviewTitle hasOutcome={hasOutcome} titleRef={titleRef} />}
      description={hasOutcome ? undefined : t("system:storageReviewDescription")}
      contentTestId={id}
      bodyClassName="flex min-h-0 flex-col overflow-hidden p-0"
    >
      {children}
    </SettingsDialog>
  );
}

export function ReviewDrawer(props: ReviewSurfaceProps) {
  return <ReviewSurface {...props} id="storage-review-drawer" />;
}

export function ReviewDialog(props: ReviewSurfaceProps) {
  return <ReviewSurface {...props} id="storage-review-dialog" />;
}
