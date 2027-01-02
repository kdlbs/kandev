import { IconArrowLeft } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { controlSizingClassName } from "@kandev/ui/control-sizing";

/** The icon button a settings dialog shows before its title to go back a level. */
export function DialogBackButton({
  label,
  onClick,
  testId,
}: {
  label: string;
  onClick: () => void;
  testId: string;
}) {
  return (
    <Button
      type="button"
      variant="ghost"
      size="icon"
      className={controlSizingClassName("icon", "-ml-2 shrink-0 text-muted-foreground")}
      aria-label={label}
      title={label}
      onClick={onClick}
      data-testid={testId}
    >
      <IconArrowLeft className="size-4" aria-hidden="true" />
    </Button>
  );
}
