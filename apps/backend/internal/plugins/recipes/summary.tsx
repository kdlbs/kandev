export default function MySummary() {
  const workflows = useWorkflows();
  const [selected, setSelected] = useSaved("summary.workflow", "");
  const options = workflows.workflows.map((workflow) => ({ value: workflow.name, label: workflow.name }));
  return (
    <Stack>
      {workflows.error && <EmptyState title={workflows.error} />}
      {!workflows.loading && options.length === 0 && <EmptyState title="No workflows yet" />}
      {options.length > 0 && (
        <Select label="Workflow" value={selected} onValueChange={setSelected} options={options} />
      )}
      <Progress label="Workflows loaded" value={workflows.loading ? 0 : options.length} max={Math.max(options.length, 1)} />
    </Stack>
  );
}
