import { TaskCreateDialog } from "@/components/task-create-dialog";
import { useRouter } from "@/lib/routing/client-router";
import { linkToTask } from "@/lib/links";

export type MobileTaskStep = {
  id: string;
  title: string;
  events?: {
    on_enter?: Array<{ type: string; config?: Record<string, unknown> }>;
    on_turn_complete?: Array<{ type: string; config?: Record<string, unknown> }>;
  };
};

export function MobileTasksCreateDialog({
  open,
  onOpenChange,
  workspaceId,
  workflowId,
  steps,
  onCreated,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  workspaceId: string;
  workflowId: string | null;
  steps: MobileTaskStep[];
  onCreated: () => Promise<void>;
}) {
  const router = useRouter();
  return (
    <TaskCreateDialog
      open={open}
      onOpenChange={onOpenChange}
      mode="create"
      workspaceId={workspaceId}
      workflowId={workflowId}
      defaultStepId={steps[0]?.id ?? null}
      steps={steps}
      onSuccess={(task, _mode, meta) => {
        onOpenChange(false);
        void onCreated();
        if (meta?.startedAgent && meta.autoFocus !== false && !meta.willNavigate) {
          router.push(linkToTask(task.id));
        }
      }}
    />
  );
}
