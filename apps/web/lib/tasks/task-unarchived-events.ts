type TaskUnarchivedListener = (taskId: string) => void;

const listeners = new Set<TaskUnarchivedListener>();

export function subscribeToTaskUnarchived(listener: TaskUnarchivedListener) {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

export function announceTaskUnarchived(taskId: string) {
  for (const listener of [...listeners]) listener(taskId);
}
