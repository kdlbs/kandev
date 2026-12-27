export type TodoStatus = "pending" | "in_progress" | "completed" | "failed" | "cancelled";

export type TodoDisplayItem = {
  text: string;
  done?: boolean;
  status?: TodoStatus;
};

export function resolveStatus(todo: TodoDisplayItem): TodoStatus {
  if (todo.status) return todo.status;
  return todo.done ? "completed" : "pending";
}

/**
 * Progress shared by every todo surface. Cancelled items count neither as done
 * nor as remaining work. The current item is the first one in progress, else
 * the first pending one, or -1 when nothing is left to do.
 */
export function getTodoProgress(todos: TodoDisplayItem[]) {
  const statuses = todos.map(resolveStatus);
  const total = statuses.filter((status) => status !== "cancelled").length;
  const completed = statuses.filter((status) => status === "completed").length;
  const active = statuses.indexOf("in_progress");
  return {
    total,
    completed,
    percent: total === 0 ? 0 : Math.round((completed / total) * 100),
    currentIndex: active === -1 ? statuses.indexOf("pending") : active,
  };
}
