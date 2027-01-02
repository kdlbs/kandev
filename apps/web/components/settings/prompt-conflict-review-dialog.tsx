"use client";

import { useState } from "react";
import { useTranslation } from "react-i18next";
import { IconAlertTriangle } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { PromptConflictReviewList } from "@/components/settings/prompt-conflict-review";
import { SettingsDialog } from "@/components/settings/settings-dialog";
import { settingsActionClassName } from "@/components/settings/settings-control";
import { useAppStore } from "@/components/state-provider";
import { isConflictedPrompt } from "@/hooks/domains/settings/use-prompt-conflict-count";
import {
  usePromptConflictResolver,
  type PromptConflictResolver,
} from "@/hooks/domains/settings/use-prompt-conflict-resolver";

type BannerProps = { names: string[]; busy: boolean; onReview: () => void };

function PromptConflictBanner({ names, busy, onReview }: BannerProps) {
  const { t } = useTranslation();
  const count = names.length;
  return (
    <div
      role="alert"
      className="flex flex-wrap items-center gap-3 rounded-lg border border-amber-500/60 bg-amber-500/10 p-4"
      data-testid="prompt-conflict-banner"
    >
      <IconAlertTriangle className="h-5 w-5 shrink-0 text-amber-500" aria-hidden />
      <div className="min-w-0 flex-1 space-y-1">
        <div className="text-sm font-semibold text-foreground">
          {t("settings:promptConflictBannerTitle", { count })}
        </div>
        <div className="text-sm text-muted-foreground">
          {t("settings:promptConflictBanner", {
            count,
            names: names.map((name) => `@${name}`).join(", "),
          })}
        </div>
      </div>
      <Button
        type="button"
        size="sm"
        onClick={onReview}
        disabled={busy}
        className={settingsActionClassName("cursor-pointer max-md:w-full")}
        data-testid="prompt-conflict-banner-review"
      >
        {t("settings:promptConflictReview")}
      </Button>
    </div>
  );
}

type DialogProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  resolver: PromptConflictResolver;
};

function PromptConflictReviewDialog({ open, onOpenChange, resolver }: DialogProps) {
  const { t } = useTranslation();
  const changeOpen = (next: boolean) => {
    if (!next) resolver.review.close();
    onOpenChange(next);
  };
  const apply = async () => {
    if (await resolver.apply()) onOpenChange(false);
  };
  return (
    <SettingsDialog
      open={open}
      onOpenChange={changeOpen}
      title={t("settings:promptConflictReviewTitle")}
      description={t("settings:promptConflictResolveDescription")}
      size="wide"
      contentTestId="prompt-conflict-dialog"
      footer={
        <>
          <Button
            type="button"
            variant="outline"
            onClick={() => changeOpen(false)}
            disabled={resolver.busy}
            className={settingsActionClassName("cursor-pointer")}
          >
            {t("common:cancel")}
          </Button>
          <Button
            type="button"
            onClick={() => void apply()}
            disabled={resolver.busy || !resolver.review.active}
            className={settingsActionClassName("cursor-pointer")}
            data-testid="prompt-conflict-apply"
          >
            {t("settings:promptConflictApply")}
          </Button>
        </>
      }
    >
      <PromptConflictReviewList review={resolver.review} />
    </SettingsDialog>
  );
}

export function PromptConflictNotice() {
  const prompts = useAppStore((state) => state.prompts.items);
  const names = prompts.filter(isConflictedPrompt).map((prompt) => prompt.name);
  const resolver = usePromptConflictResolver();
  const [open, setOpen] = useState(false);
  const startReview = async () => {
    if (await resolver.load()) setOpen(true);
  };
  return (
    <>
      {names.length > 0 && (
        <PromptConflictBanner
          names={names}
          busy={resolver.busy}
          onReview={() => void startReview()}
        />
      )}
      <PromptConflictReviewDialog open={open} onOpenChange={setOpen} resolver={resolver} />
    </>
  );
}
