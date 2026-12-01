import { useAppStore } from "@/components/state-provider";
import { useFeature } from "@/hooks/domains/features/use-feature";

export function useInstancePluginAuthority() {
  const mode = useAppStore((state) => state.auth.mode);
  const user = useAppStore((state) => state.auth.user);
  const multiTenancy = useFeature("multiTenancy");
  if (mode === "disabled") return !multiTenancy;
  if (mode !== "enabled" || !user) return false;
  return multiTenancy ? user.is_operator === true : user.role === "admin";
}
