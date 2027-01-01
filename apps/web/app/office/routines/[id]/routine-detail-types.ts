import type { RoutineStatus } from "@/lib/state/slices/office/types";

export type DraftState = {
  name: string;
  description: string;
  // Undefined means the stored status is not one of the three selectable
  // options; the control shows no selection and a save omits the field.
  status: RoutineStatus | undefined;
  assigneeAgentProfileId: string;
  concurrencyPolicy: string;
  catchUpPolicy: string;
  catchUpMax: string;
  triggerKind: "cron" | "webhook";
  cronExpression: string;
  timezone: string;
};
