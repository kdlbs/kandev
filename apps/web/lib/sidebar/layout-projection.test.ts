import { describe, expect, it } from "vitest";
import { CoordinatorIcon } from "@/lib/coordinator/icon";
import { defaultSidebarLayout, usesDefaultSidebarNodes, type SidebarLayout } from "./layout-types";
import { materializeSidebarPluginNodes, projectSidebarLayout } from "./layout-projection";

const SLACK_ID = "plugin:p:slack";
const PAGE_A = "plugin:kandev-card-page:card-a";
const PAGE_B = "plugin:kandev-card-page:card-b";
const OTHER_PLUGIN = "plugin:other:home";

const cardPage = (id: string) => ({
  target: { kind: "destination" as const, id },
  label: id,
  pluginItemId: id.split(":").at(-1),
  section: "plugins" as const,
  source: "plugin" as const,
  available: true,
});

const catalog = [
  { target: { kind: "destination" as const, id: "github" }, label: "GitHub", available: true },
  {
    target: { kind: "destination" as const, id: SLACK_ID },
    label: "Slack",
    pluginItemId: "slack",
    section: "integrations" as const,
    source: "plugin" as const,
    available: true,
  },
];

const EXPECTED_NODE_IDS = [
  "new-task",
  "home",
  "inbox",
  "needs-you-inbox",
  "coordinators",
  "automations",
  "canvases",
  "integrations",
  SLACK_ID,
];
const EXPECTED_NODE_LABELS = [
  "New Task",
  "Home",
  "Office Inbox",
  "Inbox",
  "Coordinators",
  "Automations",
  "Canvases",
  "Integrations",
  "Slack",
];

describe("default sidebar navigation", () => {
  it("recognizes the projected defaults and a persisted reset", () => {
    const layout = defaultSidebarLayout();
    expect(usesDefaultSidebarNodes(layout)).toBe(true);
    expect(usesDefaultSidebarNodes({ ...layout, revision: 3 })).toBe(true);
  });

  it("defers to saved visibility, order and future layout versions", () => {
    const layout = defaultSidebarLayout();
    expect(usesDefaultSidebarNodes({ ...layout, nodes: layout.nodes.toReversed() })).toBe(false);
    layout.nodes[0].visible = false;
    expect(usesDefaultSidebarNodes(layout)).toBe(false);
    expect(usesDefaultSidebarNodes({ ...defaultSidebarLayout(), unsupportedVersion: true })).toBe(
      false,
    );
  });
});

describe("sidebar layout projection", () => {
  it("keeps protected defaults and appends newly registered plugin entries", () => {
    const projected = projectSidebarLayout(defaultSidebarLayout(), catalog, {
      builtinLabels: {
        home: "Home",
        inbox: "Office Inbox",
        needs_you_inbox: "Inbox",
        coordinators: "Coordinators",
        new_task: "New Task",
        automations: "Automations",
        canvases: "Canvases",
        integrations: "Integrations",
      },
    });

    expect(projected.nodes.map((node) => node.id)).toEqual(EXPECTED_NODE_IDS);
    expect(projected.nodes.map((node) => node.label)).toEqual(EXPECTED_NODE_LABELS);
    expect(projected.nodes.find((node) => node.id === SLACK_ID)).toMatchObject({
      pluginItemId: "slack",
    });
    expect(projected.protectedNodeIds).toContain("tasks");
  });

  it("retains unavailable references in their saved position", () => {
    const layout: SidebarLayout = {
      ...defaultSidebarLayout(),
      nodes: [
        {
          id: "group",
          kind: "shortcuts",
          visible: true,
          name: "Pinned",
          shortcuts: [
            { id: "missing", target: { kind: "automation", id: "gone" } },
            { id: "github", target: { kind: "destination", id: "github" } },
          ],
        },
      ],
    };

    const projected = projectSidebarLayout(layout, catalog, { unavailableLabel: "Unavailable" });
    const shortcuts = projected.nodes[0]?.shortcuts ?? [];

    expect(shortcuts.map((shortcut) => shortcut.target.id)).toEqual(["gone", "github"]);
    expect(shortcuts[0]).toMatchObject({ label: "Unavailable", available: false });
    expect(shortcuts[1]).toMatchObject({ label: "GitHub", available: true });
  });

  it("materializes a hidden plugin node without hiding its pinned shortcut", () => {
    const layout: SidebarLayout = {
      ...defaultSidebarLayout(),
      nodes: [
        {
          id: SLACK_ID,
          kind: "plugin",
          visible: false,
          destinationId: SLACK_ID,
        },
        {
          id: "group",
          kind: "shortcuts",
          visible: true,
          name: "Pinned",
          shortcuts: [{ id: "slack-pin", target: { kind: "destination", id: SLACK_ID } }],
        },
      ],
    };
    const materialized = materializeSidebarPluginNodes(layout, catalog);
    const projected = projectSidebarLayout(materialized, catalog, {
      unavailableLabel: "Unavailable",
    });

    expect(projected.nodes.find((node) => node.id === SLACK_ID)?.visible).toBe(false);
    expect(projected.nodes.find((node) => node.id === "group")?.shortcuts[0]).toMatchObject({
      label: "Slack",
      available: true,
    });
  });
});

describe("chat card page sidebar placement", () => {
  it("puts card pages after Canvases and leaves other plugin groups in place", () => {
    const projected = projectSidebarLayout(defaultSidebarLayout(), [
      ...catalog,
      cardPage(OTHER_PLUGIN),
      cardPage(PAGE_A),
      cardPage(PAGE_B),
    ]);
    const ids = projected.nodes.map((node) => node.id);

    expect(ids.indexOf(OTHER_PLUGIN)).toBe(ids.indexOf("new-task") + 1);
    expect(ids.slice(ids.indexOf("canvases"), ids.indexOf("integrations") + 1)).toEqual([
      "canvases",
      PAGE_A,
      PAGE_B,
      "integrations",
    ]);
    expect(ids.indexOf(SLACK_ID)).toBe(ids.indexOf("integrations") + 1);
  });

  it("keeps a saved card page position", () => {
    const layout = defaultSidebarLayout();
    const homeIndex = layout.nodes.findIndex((node) => node.destinationId === "home");
    layout.nodes.splice(homeIndex + 1, 0, {
      id: PAGE_A,
      kind: "plugin",
      visible: true,
      destinationId: PAGE_A,
    });

    const projected = projectSidebarLayout(layout, [cardPage(PAGE_A)]);
    const ids = projected.nodes.map((node) => node.id);

    expect(ids.indexOf(PAGE_A)).toBe(homeIndex + 1);
  });

  it("keeps a saved card page as a loading row until the current cards have settled", () => {
    const layout = defaultSidebarLayout();
    layout.nodes.push({ id: PAGE_A, kind: "plugin", visible: true, destinationId: PAGE_A });

    const loading = projectSidebarLayout(layout, [], {
      unavailableLabel: "Unavailable",
      loadingLabel: "Loading…",
      chatCardPagesLoading: true,
    });
    expect(loading.nodes.find((node) => node.id === PAGE_A)).toMatchObject({
      label: "Loading…",
      available: true,
    });

    const settled = projectSidebarLayout(layout, [], {
      unavailableLabel: "Unavailable",
      loadingLabel: "Loading…",
      chatCardPagesLoading: false,
    });
    expect(settled.nodes.find((node) => node.id === PAGE_A)).toMatchObject({
      label: "Unavailable",
      available: false,
    });
  });

  it("uses the normal plugin position when Canvases is absent", () => {
    const layout = defaultSidebarLayout();
    layout.nodes = layout.nodes.filter((node) => node.destinationId !== "canvases");

    const projected = projectSidebarLayout(layout, [cardPage(PAGE_A)]);
    const ids = projected.nodes.map((node) => node.id);

    expect(ids.indexOf(PAGE_A)).toBe(ids.indexOf("new-task") + 1);
  });
});

describe("sidebar layout eligibility", () => {
  it("marks a saved plugin destination unavailable while retaining its placement", () => {
    const layout: SidebarLayout = {
      ...defaultSidebarLayout(),
      nodes: [
        {
          id: "plugin:removed:home",
          kind: "plugin",
          visible: true,
          destinationId: "plugin:removed:home",
        },
      ],
    };

    const projected = projectSidebarLayout(layout, catalog, { unavailableLabel: "Unavailable" });

    expect(projected.nodes[0]).toMatchObject({
      id: "plugin:removed:home",
      label: "Unavailable",
      available: false,
    });
  });

  it("restores a saved plugin destination and its shortcut when it becomes eligible again", () => {
    const layout: SidebarLayout = {
      ...defaultSidebarLayout(),
      nodes: [
        ...defaultSidebarLayout().nodes,
        { id: SLACK_ID, kind: "plugin", visible: true, destinationId: SLACK_ID },
        {
          id: "group",
          kind: "shortcuts",
          visible: true,
          name: "Pinned",
          shortcuts: [{ id: "slack-pin", target: { kind: "destination", id: SLACK_ID } }],
        },
      ],
    };
    const unavailableCatalog = catalog.filter((entry) => entry.target.id !== SLACK_ID);

    const hidden = projectSidebarLayout(layout, unavailableCatalog, {
      unavailableLabel: "Unavailable",
    });
    const restored = projectSidebarLayout(layout, catalog, { unavailableLabel: "Unavailable" });

    expect(hidden.nodes.map((node) => node.id)).toEqual(restored.nodes.map((node) => node.id));
    expect(hidden.nodes.find((node) => node.id === SLACK_ID)).toMatchObject({
      label: "Unavailable",
      available: false,
    });
    expect(hidden.nodes.find((node) => node.id === "group")?.shortcuts[0]).toMatchObject({
      label: "Unavailable",
      available: false,
    });
    expect(restored.nodes.find((node) => node.id === SLACK_ID)).toMatchObject({
      label: "Slack",
      available: true,
    });
    expect(restored.nodes.find((node) => node.id === "group")?.shortcuts[0]).toMatchObject({
      label: "Slack",
      available: true,
    });
  });

  it("projects Coordinator metadata while keeping its saved choice unavailable when flagged off", () => {
    const projected = projectSidebarLayout(
      {
        ...defaultSidebarLayout(),
        nodes: [
          {
            id: "coordinators",
            kind: "builtin",
            visible: false,
            destinationId: "coordinators",
          },
        ],
      },
      [],
      {
        unavailableLabel: "Unavailable",
        builtinLabels: { coordinators: "Coordinators" },
        builtinContext: {
          hasWorkspace: true,
          inOffice: false,
          features: { coordinator: false, canvases: false, needsYouInbox: false },
        },
      },
    );

    expect(projected.nodes).toHaveLength(1);
    expect(projected.nodes[0]).toMatchObject({
      id: "coordinators",
      label: "Coordinators",
      icon: CoordinatorIcon,
      available: false,
      visible: false,
    });
  });
});
