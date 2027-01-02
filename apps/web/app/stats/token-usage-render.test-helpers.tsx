import { render } from "@testing-library/react";
import { TooltipProvider } from "@kandev/ui/tooltip";
import type { ReactElement } from "react";

export function renderUsage(element: ReactElement) {
  return render(element, { wrapper: TooltipProvider });
}
