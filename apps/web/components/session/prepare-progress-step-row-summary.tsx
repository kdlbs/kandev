import type { PrepareStepInfo } from "@/lib/state/slices/session-runtime/types";
import { StepIcon } from "./prepare-step-icon";

export function StepRowSummary({
  step,
  isWarning,
  nameClass,
  displayName,
  inlineCommand,
  duration,
  hasExpandable,
  detailsExpanded,
  onToggle,
}: {
  step: PrepareStepInfo;
  isWarning: boolean;
  nameClass: string;
  displayName: string;
  inlineCommand?: string;
  duration: string | null;
  hasExpandable: boolean;
  detailsExpanded: boolean;
  onToggle: () => void;
}) {
  return (
    // A row with a toggle is as tall as its tap area, so neighbours never overlap.
    <div className="flex min-w-0 flex-wrap items-center gap-2 max-md:has-[button]:min-h-11">
      <div className="flex-shrink-0">
        <StepIcon status={step.status} hasWarning={Boolean(step.warning)} isWarning={isWarning} />
      </div>
      <span className={nameClass}>{displayName}</span>
      {inlineCommand && (
        <code className="text-muted-foreground/50 min-w-0 break-all font-mono text-[10px]">
          {inlineCommand}
        </code>
      )}
      {duration && <span className="text-muted-foreground/40 text-[10px]">{duration}</span>}
      {hasExpandable && (
        <button
          type="button"
          className="phone-hit-area text-muted-foreground/40 hover:text-muted-foreground/70 cursor-pointer text-[10px]"
          onClick={onToggle}
          data-testid="prepare-step-details-toggle"
        >
          {detailsExpanded ? "[-]" : "[+]"}
        </button>
      )}
    </div>
  );
}
