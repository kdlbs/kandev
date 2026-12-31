"use client";

import { useMemo } from "react";
import { Card, CardContent } from "@kandev/ui/card";
import { KanbanCardBody } from "@/components/kanban-card-content";
import {
  KanbanCardLatestMessage,
  useCardLatestMessage,
} from "@/components/kanban-card-latest-message";
import {
  resolveTaskRepositoryChips,
  type RepositoryChip,
  type Task,
} from "@/components/kanban-card";
import { useAppStore } from "@/components/state-provider";
import type { Repository } from "@/lib/types/http";
import { cn } from "@/lib/utils";

function KanbanCardPreviewLayout({
  task,
  repositoryChips,
}: {
  task: Task;
  repositoryChips: RepositoryChip[];
}) {
  const latestMessage = useCardLatestMessage(task);
  return (
    <Card
      size="sm"
      className={cn(
        "w-full py-0 cursor-grabbing shadow-lg ring-0 pointer-events-none border border-border",
        latestMessage && "data-[size=sm]:gap-0.5 data-[size=sm]:py-1 data-[size=sm]:pb-0",
      )}
    >
      <CardContent className="px-2 py-1">
        <KanbanCardBody
          task={task}
          repositoryChips={repositoryChips}
          hideDescription={latestMessage !== null}
        />
      </CardContent>
      {latestMessage && <KanbanCardLatestMessage task={task} message={latestMessage} />}
    </Card>
  );
}

export function KanbanCardPreview({ task }: { task: Task }) {
  const repositoriesByWorkspace = useAppStore((state) => state.repositories.itemsByWorkspaceId);
  const repositoryChips = useMemo(
    () =>
      resolveTaskRepositoryChips(
        task,
        Object.values(repositoriesByWorkspace).flat() as Repository[],
      ),
    [repositoriesByWorkspace, task],
  );

  return <KanbanCardPreviewLayout task={task} repositoryChips={repositoryChips} />;
}
