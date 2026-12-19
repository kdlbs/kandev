"use client";

import { useEffect } from "react";
import { IconLoader2, IconSearch, IconX } from "@tabler/icons-react";
import { Input } from "@kandev/ui/input";
import { PanelHeaderBar } from "./panel-primitives";

type PanelSearchHeaderProps = {
  isSearching?: boolean;
  query: string;
  searchInputRef: React.RefObject<HTMLInputElement | null>;
  onQueryChange: (event: React.ChangeEvent<HTMLInputElement>) => void;
  onClose: () => void;
  placeholder: string;
  closeLabel: string;
};

/** Search bar that replaces a panel header while search is active. */
export function PanelSearchHeader({
  isSearching = false,
  query,
  searchInputRef,
  onQueryChange,
  onClose,
  placeholder,
  closeLabel,
}: PanelSearchHeaderProps) {
  useEffect(() => {
    searchInputRef.current?.focus();
  }, [searchInputRef]);

  return (
    <PanelHeaderBar className="group/header max-md:px-2">
      {isSearching ? (
        <IconLoader2 className="h-3.5 w-3.5 text-muted-foreground animate-spin shrink-0" />
      ) : (
        <IconSearch className="h-3.5 w-3.5 text-muted-foreground shrink-0" />
      )}
      <Input
        ref={searchInputRef}
        type="text"
        controlSize="none"
        value={query}
        onChange={onQueryChange}
        onKeyDown={(e) => {
          if (e.key === "Escape") onClose();
        }}
        placeholder={placeholder}
        className="flex-1 min-w-0 h-5 text-xs border-none bg-transparent shadow-none focus-visible:ring-0 px-2"
      />
      <button
        type="button"
        aria-label={closeLabel}
        className="inline-flex h-6 w-6 shrink-0 items-center justify-center text-muted-foreground hover:text-foreground cursor-pointer max-md:h-11 [@media(pointer:coarse)]:h-11 max-md:w-11 [@media(pointer:coarse)]:w-11"
        onClick={onClose}
      >
        <IconX className="h-3.5 w-3.5" />
      </button>
    </PanelHeaderBar>
  );
}
