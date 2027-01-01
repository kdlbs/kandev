import { t } from "@/lib/i18n";
import {
  clearAgentsPanelAutoSession,
  clearAgentsPanelClosedByUser,
} from "@/lib/agents-panel-storage";
import { focusOrAddPanel } from "./dockview-layout-builders";
import {
  addSessionPanel,
  addSidePanel,
  buildReviewPanelActions,
  type SidePanelOpts,
  type StoreGet,
  type StoreSet,
} from "./dockview-panel-actions";
import { buildTerminalPanelActions } from "./dockview-terminal-panel-actions";
import { RIGHT_TOP_GROUP } from "./layout-manager";
import { panelTitle } from "./layout-manager/panel-title";
import {
  parsePluginPanelId,
  pluginPanelId,
  PLUGIN_PANEL_COMPONENT,
  PLUGIN_PANEL_TAB_COMPONENT,
} from "./layout-manager/plugin-panels";

let scrollTargetToken = 0;

/**
 * Build the transcript actions: `scrollTranscriptToMessage` activates (or
 * adds) the session's chat panel and records a scroll target;
 * `clearScrollTarget`/`clearScrollTargetForOwner` clear it;
 * `addVscodePanel`/`openInternalVscode` open or focus the VSCode panel.
 */
function buildTranscriptActions(set: StoreSet, get: StoreGet) {
  return {
    scrollTranscriptToMessage: (sessionId: string, messageId: string, title: string): boolean => {
      const { api: dockviewApi, centerGroupId } = get();
      if (!dockviewApi) return false;
      const sessionPanelId = `session:${sessionId}`;
      const targetPanel = dockviewApi.getPanel(sessionPanelId) ?? dockviewApi.getPanel("chat");
      if (targetPanel) {
        targetPanel.api.setActive();
      } else {
        addSessionPanel(dockviewApi, centerGroupId, sessionId, title);
      }
      scrollTargetToken += 1;
      set({
        scrollTarget: {
          sessionId,
          messageId,
          token: scrollTargetToken,
          hostPanelId: targetPanel?.id ?? sessionPanelId,
        },
      });
      return true;
    },
    clearScrollTarget: (token: number) => {
      if (get().scrollTarget?.token === token) set({ scrollTarget: null });
    },
    clearScrollTargetForOwner: (sessionId: string, hostPanelId: string) => {
      const target = get().scrollTarget;
      if (target?.sessionId === sessionId && target.hostPanelId === hostPanelId) {
        set({ scrollTarget: null });
      }
    },
    addVscodePanel: () => {
      const { api, centerGroupId } = get();
      if (!api) return;
      focusOrAddPanel(api, {
        id: "vscode",
        component: "vscode",
        title: panelTitle("vscode"),
        position: { referenceGroup: centerGroupId },
      });
    },
    openInternalVscode: (_goto: { file: string; line: number; col: number } | null) => {
      const { api, centerGroupId } = get();
      if (!api) return;
      const existing = api.getPanel("vscode");
      if (existing) {
        existing.api.setActive();
        return;
      }
      focusOrAddPanel(api, {
        id: "vscode",
        component: "vscode",
        title: panelTitle("vscode"),
        position: { referenceGroup: centerGroupId },
      });
    },
  };
}

function buildSubscriptionsPanelAction(get: StoreGet) {
  return {
    addSubscriptionsPanel: (opts?: SidePanelOpts) => {
      const { api, centerGroupId } = get();
      if (!api) return;
      addSidePanel(
        api,
        centerGroupId,
        {
          id: "subscriptions",
          component: "subscriptions",
          title: panelTitle("subscriptions"),
        },
        opts,
      );
    },
  };
}

/**
 * Build the single-instance side-panel actions (plan, plugin task panel,
 * todos) via shared placement rules, plus
 * `closePluginPanels` which removes every open panel contributed by a plugin.
 */
function buildSidePanelActions(get: StoreGet) {
  const addCenteredPanel = (id: "task-graph" | "workflow-usage", opts?: SidePanelOpts) => {
    const { api, centerGroupId } = get();
    if (!api) return;
    addSidePanel(
      api,
      centerGroupId,
      { id, component: id, title: panelTitle(id) },
      { inCenter: true, ...opts },
    );
  };
  return {
    addPlanPanel: (opts?: SidePanelOpts) => {
      const { api, centerGroupId } = get();
      if (!api) return;
      addSidePanel(
        api,
        centerGroupId,
        { id: "plan", component: "plan", title: panelTitle("plan"), tabComponent: "planTab" },
        opts,
      );
    },
    addPluginPanel: (pluginId: string, panelKey: string, title: string, opts?: SidePanelOpts) => {
      const { api, centerGroupId } = get();
      if (!api) return;
      addSidePanel(
        api,
        centerGroupId,
        {
          id: pluginPanelId(pluginId, panelKey),
          component: PLUGIN_PANEL_COMPONENT,
          title,
          tabComponent: PLUGIN_PANEL_TAB_COMPONENT,
          params: { pluginId, panelKey },
        },
        opts,
      );
    },
    closePluginPanels: (pluginId: string) => {
      const { api } = get();
      if (!api) return;
      api.panels
        .filter((panel) => parsePluginPanelId(panel.id)?.pluginId === pluginId)
        .forEach((panel) => api.removePanel(panel));
    },
    addTodosPanel: (opts?: SidePanelOpts) => {
      const { api, centerGroupId } = get();
      if (!api) return;
      addSidePanel(
        api,
        centerGroupId,
        { id: "todos", component: "todos", title: panelTitle("todos") },
        opts,
      );
    },
    addEnvironmentPanel: (opts?: SidePanelOpts) => {
      const { api, centerGroupId } = get();
      if (!api) return;
      addSidePanel(
        api,
        centerGroupId,
        { id: "environment", component: "environment", title: panelTitle("environment") },
        opts,
      );
    },
    addEnvironmentSetupPanel: (opts?: SidePanelOpts) => {
      const { api, centerGroupId } = get();
      if (!api) return;
      const id = "environment-setup";
      addSidePanel(
        api,
        centerGroupId,
        { id, component: id, title: panelTitle(id), tabComponent: "environmentSetupTab" },
        { inCenter: true, ...opts },
      );
    },
    ...buildSubscriptionsPanelAction(get),
    addTaskGraphPanel: (opts?: SidePanelOpts) => addCenteredPanel("task-graph", opts),
    addWorkflowUsagePanel: (opts?: SidePanelOpts) => addCenteredPanel("workflow-usage", opts),
    addBackgroundWorkPanel: buildBackgroundWorkPanelAction(get),
    addSubagentPanel: buildSubagentPanelAction(get),
    addAgentsPanel: buildAgentsPanelAction(get),
  };
}

function buildAgentsPanelAction(get: StoreGet) {
  return (
    opts?: SidePanelOpts & {
      sessionId?: string;
    },
  ) => {
    const { api, centerGroupId } = get();
    if (!api || !opts?.sessionId) return;
    const id = "subagents";
    const title = panelTitle(id);
    const params = { sessionId: opts.sessionId };
    // An explicit open takes ownership of the panel: clear automatic presence
    // and any earlier closure so the panel stays until the user closes it.
    clearAgentsPanelAutoSession();
    clearAgentsPanelClosedByUser(opts.sessionId);
    const existing = api.getPanel(id);
    if (existing) {
      existing.setTitle(title);
      existing.api.updateParameters(params);
      if (!opts.quiet) existing.api.setActive();
      return;
    }
    const hasRightTopGroup = api.groups.some((group) => group.id === RIGHT_TOP_GROUP);
    if (hasRightTopGroup) {
      focusOrAddPanel(
        api,
        {
          id,
          component: id,
          title,
          params,
          position: { referenceGroup: RIGHT_TOP_GROUP },
        },
        opts.quiet ?? false,
      );
      return;
    }
    addSidePanel(
      api,
      centerGroupId,
      { id, component: id, title, params },
      { quiet: opts.quiet, inCenter: opts.inCenter, groupId: opts.groupId },
    );
  };
}

function buildSubagentPanelAction(get: StoreGet) {
  return (
    opts?: SidePanelOpts & {
      sessionId?: string;
      callId?: string;
      title?: string;
    },
  ) => {
    const { api, centerGroupId } = get();
    if (!api || !opts?.sessionId || !opts?.callId) return;
    const id = `subagent:${opts.sessionId}:${opts.callId}`;
    const title = opts.title || t("task:subagent");
    const params = {
      sessionId: opts.sessionId,
      callId: opts.callId,
      title,
    };
    const existing = api.getPanel(id);
    if (existing) {
      existing.setTitle(title);
      existing.api.updateParameters(params);
      if (!opts.quiet) existing.api.setActive();
      return;
    }
    addSidePanel(
      api,
      centerGroupId,
      {
        id,
        component: "subagent",
        title,
        params,
      },
      opts.groupId
        ? { groupId: opts.groupId, quiet: opts.quiet }
        : { inCenter: true, quiet: opts.quiet },
    );
  };
}

function buildBackgroundWorkPanelAction(get: StoreGet) {
  return (
    opts?: SidePanelOpts & {
      sessionId?: string;
      workId?: string;
      title?: string;
      history?: boolean;
    },
  ) => {
    const { api, centerGroupId } = get();
    if (!api) return;
    const sId = opts?.sessionId || "";
    const id = ["background-work", sId, opts?.workId].filter(Boolean).join(":");
    const title = opts?.title || panelTitle("background-work");
    const existing = api.getPanel(id);
    const history = opts?.history;
    const params = {
      sessionId: sId,
      workId: opts?.workId,
      ...(history
        ? {
            historyRequest: Number(existing?.params?.historyRequest ?? 0) + 1,
          }
        : {}),
    };
    if (history && existing) existing.api.updateParameters(params);
    addSidePanel(
      api,
      centerGroupId,
      {
        id,
        component: "background-work",
        title,
        params,
      },
      opts,
    );
  };
}

/**
 * Build the store's extra panel actions: transcript, side-panel, review, and
 * terminal actions. Both store accessors are required so stateful actions
 * cannot silently degrade to no-op setters in test or alternate compositions.
 */
export function buildExtraPanelActions(set: StoreSet, get: StoreGet) {
  return {
    ...buildTranscriptActions(set, get),
    ...buildSidePanelActions(get),
    ...buildReviewPanelActions(get),
    ...buildTerminalPanelActions(get),
  };
}
