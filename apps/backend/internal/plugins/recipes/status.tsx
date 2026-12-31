export default function MyAgent({ openChat }: ViewProps) {
  return (
    <StatusFrame>
      {(status) => (
        <div>
          <p>{status.agentLabel}</p>
          <p>
            <Badge variant="secondary">{status.stateLabel}</Badge>
          </p>
          <Action label="Open chat" onClick={openChat} />
        </div>
      )}
    </StatusFrame>
  );
}
