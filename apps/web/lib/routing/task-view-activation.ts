import type { MobileSessionPanel } from "@/lib/state/slices/ui/types";

export type TaskViewDestination = MobileSessionPanel | "port-forwarding";

export type TaskViewActivation = {
  taskId: string;
  workspaceId: string;
  destination: TaskViewDestination;
};

export type CommittedTaskViewActivation = Omit<TaskViewActivation, "destination"> & {
  id: string;
  destination: TaskViewDestination | null;
};
