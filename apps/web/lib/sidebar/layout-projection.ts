import { IconLoader2, IconQuestionMark } from "@tabler/icons-react";
import type { DestinationIcon } from "@/lib/navigation/types";
import {
  builtinLayoutNodeForDestination,
  defaultBuiltinLayoutContext,
  isBuiltinLayoutNodeEligible,
  type BuiltinLayoutContext,
} from "./builtin-layout-nodes";
import {
  DEFAULT_SIDEBAR_NODE_IDS,
  targetKey,
  type SidebarLayout,
  type SidebarLayoutNode,
  type SidebarShortcut,
} from "./layout-types";
import type { ShortcutCatalogEntry } from "./shortcut-catalog";
import { catalogEntryKey, unavailableShortcutIcon } from "./shortcut-catalog";

export type ProjectedShortcut = SidebarShortcut & {
  label: string;
  icon: DestinationIcon;
  href?: string;
  source: NonNullable<ShortcutCatalogEntry["source"]>;
  available: boolean;
};

export type ProjectedSidebarNode = Omit<SidebarLayoutNode, "shortcuts"> & {
  label: string;
  icon: DestinationIcon;
  pluginItemId?: ShortcutCatalogEntry["pluginItemId"];
  shortcuts: ProjectedShortcut[];
  available?: boolean;
};

export type SidebarLayoutProjection = {
  nodes: ProjectedSidebarNode[];
  protectedNodeIds: string[];
};

type ProjectionOptions = {
  unavailableLabel?: string;
  loadingLabel?: string;
  chatCardPagesLoading?: boolean;
  builtinLabels?: Record<string, string>;
  builtinContext?: BuiltinLayoutContext;
};

type ResolvedProjectionOptions = Required<ProjectionOptions>;

function unavailableShortcut(shortcut: SidebarShortcut, label: string): ProjectedShortcut {
  return {
    ...shortcut,
    label,
    icon: unavailableShortcutIcon,
    source: shortcut.target.kind === "destination" ? "builtin" : shortcut.target.kind,
    available: false,
  };
}

function projectShortcut(
  shortcut: SidebarShortcut,
  catalog: Map<string, ShortcutCatalogEntry>,
  unavailableLabel: string,
  builtinContext: BuiltinLayoutContext,
): ProjectedShortcut {
  const builtin =
    shortcut.target.kind === "destination"
      ? builtinLayoutNodeForDestination(shortcut.target.id)
      : undefined;
  if (builtin && !isBuiltinLayoutNodeEligible(builtin, builtinContext)) {
    return unavailableShortcut(shortcut, unavailableLabel);
  }
  const entry = catalog.get(catalogEntryKey({ target: shortcut.target }));
  return entry
    ? {
        ...shortcut,
        ...entry,
        source: entry.source ?? "builtin",
        icon: entry.icon ?? unavailableShortcutIcon,
      }
    : unavailableShortcut(shortcut, unavailableLabel);
}

function pluginInsertionIndex(
  nodes: SidebarLayoutNode[],
  section: ShortcutCatalogEntry["section"],
  destinationId: string,
): number {
  if (section === "plugins") {
    if (destinationId.startsWith("plugin:kandev-card-page:")) {
      const canvasesIndex = nodes.findIndex((node) => node.destinationId === "canvases");
      if (canvasesIndex >= 0) return canvasesIndex + 1;
    }
    const newTaskIndex = nodes.findIndex((node) => node.destinationId === "new_task");
    return newTaskIndex >= 0 ? newTaskIndex + 1 : 0;
  }
  if (section === "integrations") {
    const integrationsIndex = nodes.findIndex((node) => node.destinationId === "integrations");
    return integrationsIndex >= 0 ? integrationsIndex + 1 : nodes.length;
  }
  return nodes.length;
}

/**
 * Adds registered plugin destinations to the editable node list. The section
 * comes from the navigation manifest, while the saved node controls visibility
 * and ordering after the user has moved it.
 */
export function materializeSidebarPluginNodes(
  layout: SidebarLayout,
  catalog: ShortcutCatalogEntry[],
): SidebarLayout {
  const pluginEntries = catalog.filter(
    (entry) => entry.source === "plugin" && entry.target.kind === "destination",
  );
  if (pluginEntries.length === 0) return layout;

  const nodes = layout.nodes.map((node) => {
    const entry = pluginEntries.find((item) => item.target.id === node.destinationId);
    return entry?.section && node.kind === "plugin"
      ? { ...node, pluginSection: entry.section }
      : node;
  });

  if (
    pluginEntries.some((entry) => entry.section === "integrations") &&
    !nodes.some((node) => node.destinationId === "integrations")
  ) {
    const usedIds = new Set(nodes.map((node) => node.id));
    let id = "integrations";
    for (let suffix = 1; usedIds.has(id); suffix += 1) {
      id = `integrations-${suffix}`;
    }
    nodes.push({ id, kind: "builtin", visible: true, destinationId: "integrations" });
  }

  for (const entry of [...pluginEntries].reverse()) {
    if (nodes.some((node) => node.id === entry.target.id)) continue;
    const index = pluginInsertionIndex(nodes, entry.section, entry.target.id);
    nodes.splice(index, 0, {
      id: entry.target.id,
      kind: "plugin",
      visible: true,
      destinationId: entry.target.id,
      ...(entry.section ? { pluginSection: entry.section } : {}),
    });
  }
  return nodes.length === layout.nodes.length &&
    nodes.every((node, index) => node === layout.nodes[index])
    ? layout
    : { ...layout, nodes };
}

function projectBuiltinNodePresentation(
  node: SidebarLayoutNode,
  unavailableLabel: string,
  builtinLabels: Record<string, string>,
  builtinContext: BuiltinLayoutContext,
): Pick<ProjectedSidebarNode, "label" | "icon" | "pluginItemId" | "available"> {
  const builtin = builtinLayoutNodeForDestination(node.destinationId);
  const label =
    node.name ?? builtinLabels[node.destinationId ?? ""] ?? builtin?.labelKey ?? unavailableLabel;
  const available = Boolean(builtin && isBuiltinLayoutNodeEligible(builtin, builtinContext));
  return {
    label,
    icon: builtin?.icon ?? unavailableShortcutIcon,
    available,
  };
}

function isPendingCardPageDestination(
  node: SidebarLayoutNode,
  destination: ShortcutCatalogEntry | undefined,
  options: ResolvedProjectionOptions,
): boolean {
  return (
    !destination &&
    options.chatCardPagesLoading &&
    node.destinationId?.startsWith("plugin:kandev-card-page:") === true
  );
}

function projectPluginNodePresentation(
  node: SidebarLayoutNode,
  destination: ShortcutCatalogEntry | undefined,
  options: ResolvedProjectionOptions,
): Pick<ProjectedSidebarNode, "label" | "icon" | "pluginItemId" | "available"> {
  if (isPendingCardPageDestination(node, destination, options)) {
    return { label: options.loadingLabel, icon: IconLoader2, available: true };
  }
  if (!destination || destination.available === false) {
    return {
      label: destination?.label ?? options.unavailableLabel,
      icon: unavailableShortcutIcon,
      available: false,
    };
  }
  return {
    label:
      node.name ??
      destination.label ??
      (node.destinationId ? options.builtinLabels[node.destinationId] : undefined) ??
      node.id,
    icon: destination.icon ?? IconQuestionMark,
    ...(destination?.pluginItemId ? { pluginItemId: destination.pluginItemId } : {}),
    available: true,
  };
}

function projectNodePresentation(
  node: SidebarLayoutNode,
  catalog: Map<string, ShortcutCatalogEntry>,
  options: ResolvedProjectionOptions,
): Pick<ProjectedSidebarNode, "label" | "icon" | "pluginItemId" | "available"> {
  if (node.kind === "builtin") {
    return projectBuiltinNodePresentation(
      node,
      options.unavailableLabel,
      options.builtinLabels,
      options.builtinContext,
    );
  }
  const destination = node.destinationId
    ? catalog.get(`destination:${node.destinationId}`)
    : undefined;
  if (node.kind === "plugin") {
    return projectPluginNodePresentation(node, destination, options);
  }
  return {
    label:
      node.name ??
      destination?.label ??
      (node.destinationId ? options.builtinLabels[node.destinationId] : undefined) ??
      node.id,
    icon: destination?.icon ?? IconQuestionMark,
    ...(destination?.pluginItemId ? { pluginItemId: destination.pluginItemId } : {}),
    available: true,
  };
}

function projectNode(
  node: SidebarLayoutNode,
  catalog: Map<string, ShortcutCatalogEntry>,
  options: ResolvedProjectionOptions,
): ProjectedSidebarNode {
  const presentation = projectNodePresentation(node, catalog, options);
  const shortcuts = (node.shortcuts ?? []).map((shortcut) =>
    projectShortcut(shortcut, catalog, options.unavailableLabel, options.builtinContext),
  );
  return {
    ...node,
    ...presentation,
    shortcuts,
  };
}

export function projectSidebarLayout(
  layout: SidebarLayout,
  catalog: ShortcutCatalogEntry[],
  options: ProjectionOptions = {},
): SidebarLayoutProjection {
  const byTarget = new Map(catalog.map((entry) => [catalogEntryKey(entry), entry]));
  const builtinContext = options.builtinContext ?? defaultBuiltinLayoutContext();
  const nodes = materializeSidebarPluginNodes(layout, catalog).nodes.map((node) => {
    const projectionOptions: ResolvedProjectionOptions = {
      unavailableLabel: options.unavailableLabel ?? node.id,
      loadingLabel: options.loadingLabel ?? options.unavailableLabel ?? node.id,
      chatCardPagesLoading: options.chatCardPagesLoading ?? false,
      builtinLabels: options.builtinLabels ?? {},
      builtinContext,
    };
    return projectNode(node, byTarget, projectionOptions);
  });
  return {
    nodes,
    protectedNodeIds: ["tasks"],
  };
}

export function hasShortcut(layout: SidebarLayout, target: SidebarShortcut["target"]): boolean {
  return layout.nodes.some((node) =>
    node.shortcuts?.some((shortcut) => targetKey(shortcut.target) === targetKey(target)),
  );
}

export function canonicalSidebarNodeIds(): readonly string[] {
  return DEFAULT_SIDEBAR_NODE_IDS;
}
