"use client";

import type { ComponentProps, Ref } from "react";
import { useTranslation } from "react-i18next";
import { PanelSearchHeader } from "./panel-search-header";
import { FileBrowserToolbar } from "./file-browser-parts";
import { useFileBrowserSearch } from "./file-browser-hooks";

export type FileBrowserHeaderProps = {
  treeLoaded: boolean;
  search: ReturnType<typeof useFileBrowserSearch>;
  displayPath: string;
  fullPath: string;
  copied: boolean;
  expandedPathsSize: number;
  onCopyPath: (value: string) => void | Promise<void>;
  onStartCreate?: () => void;
  onOpenFolder: (opener?: HTMLButtonElement) => void;
  isOpeningFolder?: boolean;
  isFolderDisabled?: boolean;
  onCollapseAll: () => void;
  showCreateButton: boolean;
  onUploadFiles?: (mode: "files" | "folder") => void;
  onAddSources?: (opener: HTMLButtonElement) => void;
  addSourcesButtonRef?: Ref<HTMLButtonElement>;
  addSourcesDisabledReason?: string;
  viewSettings: ComponentProps<typeof FileBrowserToolbar>["viewSettings"];
};

export function FileBrowserHeader({
  treeLoaded,
  search,
  displayPath,
  fullPath,
  copied,
  expandedPathsSize,
  onCopyPath,
  onStartCreate,
  onOpenFolder,
  isOpeningFolder,
  isFolderDisabled,
  onCollapseAll,
  showCreateButton,
  onUploadFiles,
  onAddSources,
  addSourcesButtonRef,
  addSourcesDisabledReason,
  viewSettings,
}: FileBrowserHeaderProps) {
  const { t } = useTranslation();
  if (!treeLoaded) return null;
  if (search.isSearchActive) {
    return (
      <PanelSearchHeader
        isSearching={search.isSearching}
        query={search.localSearchQuery}
        searchInputRef={search.searchInputRef}
        onQueryChange={search.handleSearchChange}
        onClose={search.handleCloseSearch}
        placeholder={t("task:searchFiles2")}
        closeLabel={t("task:closeSearch")}
      />
    );
  }
  return (
    <FileBrowserToolbar
      displayPath={displayPath}
      fullPath={fullPath}
      copied={copied}
      expandedPathsSize={expandedPathsSize}
      onCopyPath={onCopyPath}
      onStartCreate={onStartCreate}
      onOpenFolder={onOpenFolder}
      isOpeningFolder={isOpeningFolder}
      isFolderDisabled={isFolderDisabled}
      onStartSearch={() => search.setIsSearchActive(true)}
      onCollapseAll={onCollapseAll}
      showCreateButton={showCreateButton}
      onUploadFiles={onUploadFiles}
      onAddSources={onAddSources}
      addSourcesButtonRef={addSourcesButtonRef}
      addSourcesDisabledReason={addSourcesDisabledReason}
      viewSettings={viewSettings}
    />
  );
}
