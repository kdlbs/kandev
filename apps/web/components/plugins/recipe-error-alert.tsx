"use client";

import { Alert, AlertDescription, AlertTitle } from "@kandev/ui/alert";
import { Button } from "@kandev/ui/button";
import { cn } from "@kandev/ui/utils";
import { useTouchTargets } from "./use-touch-targets";

export type RecipeErrorAlertProps = {
  title: string;
  description: string;
  retryLabel: string;
  onRetry: () => void;
};

/** Neutral error surface shared by recipe frames. */
export function RecipeErrorAlert({
  title,
  description,
  retryLabel,
  onRetry,
}: RecipeErrorAlertProps) {
  const touchTargets = useTouchTargets();
  return (
    <Alert>
      <AlertTitle>{title}</AlertTitle>
      <AlertDescription className="flex flex-col items-start gap-2">
        <span>{description}</span>
        <Button
          variant="outline"
          size="sm"
          className={cn(touchTargets && "min-h-11")}
          onClick={onRetry}
        >
          {retryLabel}
        </Button>
      </AlertDescription>
    </Alert>
  );
}
