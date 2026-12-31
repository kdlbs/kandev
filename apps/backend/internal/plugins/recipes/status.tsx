export default function MyAgent({ openChat }: ViewProps) {
  return (
    <StatusFrame>
      {(status) => (
        <>
          <Row>
            <span>{status.agentLabel}</span>
            <Badge variant="secondary">{status.stateLabel}</Badge>
          </Row>
          <Row>
            <Button variant="outline" onClick={openChat}>Open chat</Button>
          </Row>
        </>
      )}
    </StatusFrame>
  );
}
