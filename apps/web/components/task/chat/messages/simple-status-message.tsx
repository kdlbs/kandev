export function SimpleStatusMessage({ message }: { message: string }) {
  return (
    <div
      className="flex w-full min-w-0 items-center gap-2 py-2 sm:gap-3"
      data-testid="agent-turn-complete"
    >
      <div className="min-w-2 flex-1 h-px bg-border" />
      <span className="min-w-0 max-w-[calc(100%-1rem)] text-center text-xs text-muted-foreground/60 break-words whitespace-normal [overflow-wrap:anywhere]">
        {message}
      </span>
      <div className="min-w-2 flex-1 h-px bg-border" />
    </div>
  );
}
