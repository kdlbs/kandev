export default function MyBoard() {
  const workflows = useWorkflows();
  const move = useMoveTask();
  return (
    <TasksFrame>
      {({ steps }) => (
        <Columns>
          {steps.map((step) => (
            <Column key={step.name} title={step.name} count={step.tasks.length}>
              {step.tasks.map((task) => {
                const workflow = workflows.workflows.find((item) => item.name === task.workflowName);
                const current = workflow?.steps.indexOf(task.stepName) ?? -1;
                const nextStep = current >= 0 ? workflow?.steps[current + 1] : undefined;
                return (
                  <TaskRow key={task.id} task={task}>
                    <Button
                      disabled={workflows.loading || move.pending || nextStep === undefined}
                      onClick={() => {
                        if (nextStep) void move.run({ taskId: task.id, step: nextStep });
                      }}
                    >
                      {move.pending ? "Moving…" : "Next step"}
                    </Button>
                  </TaskRow>
                );
              })}
            </Column>
          ))}
        </Columns>
      )}
    </TasksFrame>
  );
}
