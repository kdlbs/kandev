export default function MyAgent({ openChat }: ViewProps) {
  return (
    <StatusFrame>
      {(status) => (
        <Card>
          <CardHeader>
            <CardTitle>{status.agentLabel}</CardTitle>
          </CardHeader>
          <CardContent>
            <Badge variant="secondary">{status.stateLabel}</Badge>
            <Action label="Open chat" onClick={openChat} />
          </CardContent>
        </Card>
      )}
    </StatusFrame>
  );
}
