import { Alert, AlertDescription, AlertTitle } from "@kandev/ui/alert";
import { useTranslation } from "react-i18next";
import type { TaskDeletePreflightScope } from "@/lib/api/domains/kanban-api";

const MAX_VISIBLE_FOLDERS = 10;

export function FolderOnlyDeleteNotice({ scope }: { scope: TaskDeletePreflightScope }) {
  const { t } = useTranslation();
  const folders = scope.folders.slice(0, MAX_VISIBLE_FOLDERS);
  const hiddenCount = Math.max(0, scope.folder_count - folders.length);

  return (
    <Alert
      data-testid="folder-only-delete-notice"
      className="border-primary/20 bg-primary/5 text-sm"
    >
      <AlertTitle>{t("task:deleteFolderNoticeTitle", { count: scope.folder_count })}</AlertTitle>
      <AlertDescription className="space-y-2 text-sm">
        <p>{t("task:deleteFolderNoticeDescription", { count: scope.folder_count })}</p>
        <ul className="space-y-1">
          {folders.map((folder) => (
            <li
              key={folder.local_path}
              title={folder.local_path}
              className="break-all font-mono text-xs"
            >
              {folder.local_path || folder.display_name}
            </li>
          ))}
        </ul>
        {hiddenCount > 0 ? (
          <p data-testid="folder-only-delete-more">
            {t("task:deleteFolderNoticeMore", { count: hiddenCount })}
          </p>
        ) : null}
      </AlertDescription>
    </Alert>
  );
}
