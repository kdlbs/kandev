import { createContext, useContext, useMemo, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { useOptionalAppStore } from "./state-provider";
import type { Repository } from "@/lib/types/http";
import type { RepositoryPickerSort } from "@/lib/state/slices/settings/types";
import { useRepositoryUsage } from "@/hooks/domains/repositories/use-repository-order";
import { createRepositoryOrder } from "./task-create-dialog-repository-order";
import { TaskRepositoryOrderMenu } from "./task-repository-order-menu";

type Scope = { workspaceId: string | null; repositories: Repository[] };
const TaskRepositoryContext = createContext<
  (Scope & { user: string; mode: RepositoryPickerSort }) | null
>(null);

export function TaskRepositoryOrderProvider({
  workspaceId,
  repositories,
  children,
}: Scope & { children: ReactNode }) {
  const mode = useOptionalAppStore((state) => state.userSettings.repositoryPickerSort, "recent");
  const user = useOptionalAppStore(
    (state) => JSON.stringify([state.auth?.mode, state.auth?.user?.id]),
    "",
  );
  const value = useMemo(
    () => ({ workspaceId, repositories, user, mode }),
    [workspaceId, repositories, user, mode],
  );
  return <TaskRepositoryContext.Provider value={value}>{children}</TaskRepositoryContext.Provider>;
}

function usePickerMode(saved: RepositoryPickerSort | undefined) {
  const [override, setOverride] = useState<RepositoryPickerSort>();
  if (override && (!saved || override === saved)) setOverride(undefined);
  const mode = override ?? saved;
  const sortMenu =
    saved && mode ? (
      <TaskRepositoryOrderMenu saved={saved} mode={mode} onChange={setOverride} />
    ) : null;
  return { mode, sortMenu };
}

export function useTaskRepositoryOrder(open = true) {
  const scope = useContext(TaskRepositoryContext);
  const { i18n } = useTranslation();
  const { mode, sortMenu } = usePickerMode(open ? scope?.mode : undefined);
  const { usage, refresh } = useRepositoryUsage(
    scope?.workspaceId ?? null,
    scope?.user ?? "",
    !!mode && mode !== "alphabetical",
  );
  const locale = i18n?.language;
  const order = useMemo(
    () => (scope && mode ? createRepositoryOrder(mode, locale, scope.repositories, usage) : null),
    [scope, mode, locale, usage],
  );
  return { order, refresh, sortMenu };
}
