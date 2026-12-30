import { useCallback, useState } from "react";

export function useDevcontainerFormState(config?: Record<string, string>) {
  const baselineEnabled = config?.devcontainer === "true";
  const baselineRebuild = config?.devcontainer_rebuild ?? "";
  const [useDevcontainer, setUseDevcontainer] = useState(baselineEnabled);
  // Any new value asks for a new image. The time only makes it unique.
  const [devcontainerRebuild, setDevcontainerRebuild] = useState(baselineRebuild);
  // Saving can change the stored value, for example when the option is turned
  // off. Without a request of its own, the draft follows it.
  const [knownRebuild, setKnownRebuild] = useState(baselineRebuild);
  if (knownRebuild !== baselineRebuild) {
    setKnownRebuild(baselineRebuild);
    if (devcontainerRebuild === knownRebuild) setDevcontainerRebuild(baselineRebuild);
  }
  // The same goes for the switch when somebody else saves the profile.
  const [knownEnabled, setKnownEnabled] = useState(baselineEnabled);
  if (knownEnabled !== baselineEnabled) {
    setKnownEnabled(baselineEnabled);
    if (useDevcontainer === knownEnabled) setUseDevcontainer(baselineEnabled);
  }
  const requestDevcontainerRebuild = useCallback(() => {
    setDevcontainerRebuild(new Date().toISOString());
  }, []);
  const resetDevcontainer = useCallback(() => {
    setUseDevcontainer(baselineEnabled);
    setDevcontainerRebuild(baselineRebuild);
  }, [baselineEnabled, baselineRebuild]);

  return {
    useDevcontainer,
    setUseDevcontainer,
    devcontainerRebuild,
    requestDevcontainerRebuild,
    resetDevcontainer,
  };
}
