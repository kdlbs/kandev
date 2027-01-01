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

const TaskCloudAvailabilityContext = createContext<{
  available: boolean;
  sessionId: string | null;
}>({ available: false, sessionId: null });

export function hasTaskCloudDisclosure(executorType?: string | null): boolean {
  return Boolean(executorType && TASK_CLOUD_EXECUTOR_TYPES.has(executorType));
}

export function TaskCloudAvailabilityProvider({
  available,
  sessionId = null,
  children,
}: {
  available: boolean;
  sessionId?: string | null;
  children: ReactNode;
}) {
  return (
    <TaskCloudAvailabilityContext.Provider value={{ available, sessionId }}>
      {children}
    </TaskCloudAvailabilityContext.Provider>
  );
}

export function useTaskCloudForSession(sessionId: string): boolean {
  const cloud = useContext(TaskCloudAvailabilityContext);
  return cloud.available && cloud.sessionId === sessionId;
}
