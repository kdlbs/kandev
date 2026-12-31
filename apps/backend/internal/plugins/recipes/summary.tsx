export default function MySummary() {
  return (
    <TasksFrame>
      {({ tasks, steps }) => (
        <Stack>
          <Row>
            <span>Total tasks</span>
            <Badge variant="secondary">{tasks.length}</Badge>
          </Row>
          {steps.map((step, index) => (
            <ListItem key={index}>
              <Row>
                <span>{step.name}</span>
                <Badge variant="secondary">{step.tasks.length}</Badge>
              </Row>
            </ListItem>
          ))}
        </Stack>
      )}
    </TasksFrame>
  );
}
