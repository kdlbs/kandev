"use client";

import { createContext, useContext, type ReactNode } from "react";

const TaskShellInteractiveContext = createContext(true);

/**
 * Marks whether the mounted task shell can receive interaction. A task-to-task
 * navigation keeps the outgoing shell mounted under an inert loading overlay
 * until the new read settles.
 */
export function TaskShellInteractiveProvider({
  interactive,
  children,
}: {
  interactive: boolean;
  children: ReactNode;
}) {
  return (
    <TaskShellInteractiveContext.Provider value={interactive}>
      {children}
    </TaskShellInteractiveContext.Provider>
  );
}

export function useTaskShellInteractive(): boolean {
  return useContext(TaskShellInteractiveContext);
}
