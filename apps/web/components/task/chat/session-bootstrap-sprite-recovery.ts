import type { TFunction } from "i18next";

const spriteControllerReasonKeys: Record<string, string> = {
  sprite_controller_size_mismatch: "task:sessionSpriteControllerSizeMismatch",
  sprite_controller_digest_mismatch: "task:sessionSpriteControllerDigestMismatch",
  sprite_controller_probe_failed: "task:sessionSpriteControllerProbeFailed",
  sprite_controller_cleanup_failed: "task:sessionSpriteControllerCleanupFailed",
  sprite_controller_transport_failed: "task:sessionSpriteControllerTransportFailed",
  sprite_controller_unknown: "task:sessionSpriteControllerUnknown",
};

export function spriteControllerReasonKey(reason?: string): string | undefined {
  return reason ? spriteControllerReasonKeys[reason] : undefined;
}

export function spriteControllerDetailMessage(
  reason: string | undefined,
  detail: string | undefined,
  translate: TFunction,
): string | undefined {
  const key = spriteControllerReasonKey(reason);
  return key ? translate(key) : detail || undefined;
}
