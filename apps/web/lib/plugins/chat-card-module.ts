import type { ComponentType } from "react";
import { ReviewedPluginLoadError, loadReviewedPlugin, type PluginHostFactory } from "./host";
import type { ChatCardVersion } from "./chat-card-types";

type TrialOptions = {
  render: (component: ComponentType) => Promise<void>;
  confirm: () => Promise<void>;
};

export type StartReviewedModuleOptions = {
  card: ChatCardVersion;
  hostFactory: PluginHostFactory;
  response: Response;
  signal: AbortSignal;
  trial?: TrialOptions;
};

export async function startReviewedModule(
  options: StartReviewedModuleOptions,
): Promise<ComponentType> {
  const { card, hostFactory, response, signal, trial } = options;
  const type = response.headers.get("content-type") ?? "";
  if (!type.startsWith("text/javascript")) {
    throw new ReviewedPluginLoadError("load", new Error("Invalid card module"));
  }
  const blob = await response.blob();
  if (signal.aborted) throw new DOMException("Aborted", "AbortError");
  const url = URL.createObjectURL(blob);
  let component: ComponentType | null = null;
  const cardLoad = { digest: card.digest, data: card.data, trial: Boolean(trial) };
  const scopedHostFactory: PluginHostFactory = (pluginId) =>
    hostFactory(pluginId, { card: cardLoad });
  try {
    await loadReviewedPlugin({ id: card.id, name: card.title, bundleUrl: url }, scopedHostFactory, {
      signal,
      preview: async (routes) => {
        const route = routes.find((item) => item.path === `/plugins/${card.id}`) ?? routes[0];
        if (!route) throw new Error("Card module did not register a route");
        component = route.Component;
        if (trial) await trial.render(route.Component);
      },
      confirm: async () => {
        if (trial) {
          await trial.confirm();
          cardLoad.trial = false;
        }
      },
    });
  } finally {
    URL.revokeObjectURL(url);
  }
  if (!component) throw new ReviewedPluginLoadError("start", new Error("Missing card route"));
  return component;
}
