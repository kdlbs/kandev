export type UnavailableModelChoice = "default" | "another" | "auto" | "stop";

type StoredFallback = {
  fallback_model?: string;
  auto_fallback?: boolean;
  require_exact_model?: boolean;
};

export function unavailableModelChoice(stored: StoredFallback): UnavailableModelChoice {
  if (stored.require_exact_model) return "stop";
  if (stored.auto_fallback) return "auto";
  return stored.fallback_model ? "another" : "default";
}

/** A kept alternative model survives every choice except the executor default. */
export function unavailableModelPatch(choice: UnavailableModelChoice): StoredFallback {
  return {
    require_exact_model: choice === "stop",
    auto_fallback: choice === "auto",
    ...(choice === "default" ? { fallback_model: "" } : {}),
  };
}
