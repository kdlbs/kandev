import { prioritizeIdOption } from "@/lib/utils/selector-options";
import type { ModeOption, ModeSelectorState } from "./mode-selector-state";

// presentModeChoices applies the picker's presentation rules to a mode list:
// the selected mode leads, a current mode the list lacks is prepended, and a
// picker with nothing to choose (one mode, or an empty list while the session
// is in "default" and keepLoneCurrent is false) is hidden.
export function presentModeChoices(
  currentModeId: string | null,
  availableModes: ModeOption[],
  currentMode: (id: string) => ModeOption,
  keepLoneCurrent = false,
): ModeSelectorState | undefined {
  if (!currentModeId) {
    return availableModes.length > 0 ? { currentModeId: "", availableModes } : undefined;
  }
  if (availableModes.length === 0) {
    if (currentModeId === "default" && !keepLoneCurrent) return undefined;
    return { currentModeId, availableModes: [currentMode(currentModeId)] };
  }
  if (availableModes.length <= 1) return undefined;
  return {
    currentModeId,
    availableModes: withCurrentModeFirst(availableModes, currentModeId, currentMode),
  };
}

// withCurrentModeFirst puts the current mode first, prepending its row when
// the list does not offer it.
export function withCurrentModeFirst(
  availableModes: ModeOption[],
  currentModeId: string | null,
  currentMode: (id: string) => ModeOption,
): ModeOption[] {
  if (!currentModeId || availableModes.some((mode) => mode.id === currentModeId)) {
    return prioritizeIdOption(availableModes, currentModeId);
  }
  return [currentMode(currentModeId), ...availableModes];
}
