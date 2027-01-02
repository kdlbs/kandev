import { IconAlertTriangle } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";

type BranchMetadata = {
  original_branch?: string;
  new_branch?: string;
  base_branch?: string;
};

export function BranchRecreatedWarning({ metadata }: { metadata: BranchMetadata }) {
  const { t } = useTranslation();
  const unknown = t("task:unknown");
  const originalBranch = metadata.original_branch || unknown;
  const newBranch = metadata.new_branch || unknown;
  const baseBranch = metadata.base_branch || unknown;

  return (
    <div
      className="flex items-start gap-3 rounded border border-amber-500/30 bg-amber-500/5 px-3 py-2 text-xs"
      data-testid="branch-recreated-warning"
    >
      <IconAlertTriangle className="mt-0.5 h-4 w-4 shrink-0 text-amber-500" />
      <div className="min-w-0 space-y-2 text-muted-foreground">
        <p className="font-medium text-amber-600 dark:text-amber-400">
          {t("task:branchRecreatedWarning")}
        </p>
        <div className="grid gap-1">
          <p>
            {t("task:branchRecreatedOriginal")}: <code>{originalBranch}</code>
          </p>
          <p>
            {t("task:branchRecreatedNew")}: <code>{newBranch}</code>
          </p>
          <p>
            {t("task:branchRecreatedBase")}: <code>{baseBranch}</code>
          </p>
        </div>
        <p>{t("task:branchRecreatedConversation")}</p>
        <p>{t("task:branchRecreatedCodeNotRecovered")}</p>
      </div>
    </div>
  );
}
