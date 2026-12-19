"use client";

import { createContext, useContext, type ReactNode } from "react";

const TASK_CLOUD_EXECUTOR_TYPES: ReadonlySet<string> = new Set([
  "local_docker",
  "remote_docker",
  "sprites",
  "ssh",
  "k8s",
  "plugin_remote",
]);

const TaskCloudAvailabilityContext = createContext(false);

export function hasTaskCloudDisclosure(executorType?: string | null): boolean {
  return Boolean(executorType && TASK_CLOUD_EXECUTOR_TYPES.has(executorType));
}

export function TaskCloudAvailabilityProvider({
  available,
  children,
}: {
  available: boolean;
  children: ReactNode;
}) {
  return (
    <TaskCloudAvailabilityContext.Provider value={available}>
      {children}
    </TaskCloudAvailabilityContext.Provider>
  );
}

export function useTaskCloudAvailability(): boolean {
  return useContext(TaskCloudAvailabilityContext);
}
