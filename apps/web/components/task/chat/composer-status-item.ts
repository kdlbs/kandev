/**
 * Status items in the row above the composer: one height, text and icon size,
 * with no border or resting fill. State tones override the text color only.
 */
export const COMPOSER_STATUS_ITEM_CLASS =
  "inline-flex h-6 shrink-0 items-center justify-center gap-1.5 whitespace-nowrap rounded-md px-1.5 text-xs font-medium leading-none text-muted-foreground [&>svg]:size-3.5 [&>svg]:shrink-0 max-md:min-h-11 max-md:min-w-11 [@media(pointer:coarse)]:min-h-11 [@media(pointer:coarse)]:min-w-11";

export const COMPOSER_STATUS_ACTION_CLASS = `${COMPOSER_STATUS_ITEM_CLASS} cursor-pointer transition-colors hover:bg-muted hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring`;
