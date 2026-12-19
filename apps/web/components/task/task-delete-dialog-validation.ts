export function canConfirmDeletion(
  isDeleting: boolean | undefined,
  ready: boolean,
  ticket: string,
  requiresConsent: boolean,
  consent: boolean,
) {
  return !isDeleting && ready && !!ticket && (!requiresConsent || consent);
}
