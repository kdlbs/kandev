export default function MyBoard() {
  const [title, setTitle] = React.useState("");
  const [movingId, setMovingId] = React.useState("");
  const [failedMoveId, setFailedMoveId] = React.useState("");
  const workflows = useWorkflows();
  const add = useCreateTask();
  const move = useMoveTask();

  const addTask = () => {
    const value = title.trim();
    if (value === "") return;
    void add.run({ title: value }).then((ok) => {
      if (ok) setTitle("");
    });
  };
  const moveTask = (id, step) => {
    setFailedMoveId("");
    setMovingId(id);
    void move.run({ taskId: id, step }).then((ok) => {
      setMovingId("");
      if (!ok) setFailedMoveId(id);
    });
  };

  return React.createElement(
    Stack,
    null,
    React.createElement(
      Form,
      { onSubmit: addTask },
      React.createElement(Input, {
        label: "New task",
        value: title,
        onValueChange: setTitle,
        placeholder: "What needs doing?",
      }),
      React.createElement(
        Button,
        { type: "submit", disabled: add.pending || title.trim() === "" },
        add.pending ? "Adding…" : "Add task",
      ),
    ),
    add.error
      ? React.createElement(
          "p",
          { role: "alert", className: "text-xs text-destructive" },
          add.error,
        )
      : null,
    workflows.error
      ? React.createElement(
          "p",
          { role: "alert", className: "text-xs text-destructive" },
          workflows.error,
        )
      : null,
    React.createElement(TasksFrame, { hasAddForm: true }, ({ steps }) =>
      React.createElement(
        Columns,
        null,
        steps.map((step) =>
          React.createElement(
            Column,
            { key: step.name, title: step.name, count: step.tasks.length },
            step.tasks.map((task) => {
              const workflow = workflows.workflows.find((item) => item.name === task.workflowName);
              const current = workflow?.steps.indexOf(task.stepName) ?? -1;
              const nextStep = current >= 0 ? workflow?.steps[current + 1] : undefined;
              return React.createElement(
                TaskRow,
                {
                  key: task.id,
                  task,
                  error: failedMoveId === task.id ? move.error : undefined,
                },
                nextStep === undefined
                  ? null
                  : React.createElement(
                      Button,
                      {
                        type: "button",
                        disabled: movingId === task.id,
                        onClick: () => moveTask(task.id, nextStep),
                      },
                      movingId === task.id ? "Moving…" : "Next step",
                    ),
              );
            }),
          ),
        ),
      ),
    ),
  );
}
