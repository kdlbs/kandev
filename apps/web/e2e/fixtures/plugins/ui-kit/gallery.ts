import type { KandevPlugin, PluginActionMenuProps } from "@kdlbs/plugin-sdk";

const id = "ui-kit-gallery";
const path = "/plugins/" + id;

const gallery: KandevPlugin = {
  initialize(registry, host) {
    registry.registerTranslations({
      en: {
        title: "UI Kit Gallery",
        preview: "Preview",
        results: "Results",
        loading: "Loading",
        empty: "No results",
        error: "Preview failed",
        retry: "Retry",
        save: "Save",
        unavailable: "Menu unavailable",
      },
      "pt-pt": {
        title: "Galeria de componentes",
        preview: "Pré-visualizar",
        results: "Resultados",
        loading: "A carregar",
        empty: "Sem resultados",
        error: "Falha na pré-visualização",
        retry: "Tentar novamente",
        save: "Guardar",
        unavailable: "Menu indisponível",
      },
      fr: {
        title: "Galerie de composants",
        preview: "Aperçu",
        results: "Résultats",
        loading: "Chargement",
        empty: "Aucun résultat",
        error: "Échec de l’aperçu",
        retry: "Réessayer",
        save: "Enregistrer",
        unavailable: "Menu indisponible",
      },
      ja: {
        title: "UI ギャラリー",
        preview: "プレビュー",
        results: "結果",
        loading: "読み込み中",
        empty: "結果なし",
        error: "プレビューに失敗しました",
        retry: "再試行",
        save: "保存",
        unavailable: "メニューを利用できません",
      },
      ko: {
        title: "UI 갤러리",
        preview: "미리 보기",
        results: "결과",
        loading: "불러오는 중",
        empty: "결과 없음",
        error: "미리 보기 실패",
        retry: "다시 시도",
        save: "저장",
        unavailable: "메뉴를 사용할 수 없습니다",
      },
      "zh-cn": {
        title: "组件库",
        preview: "预览",
        results: "结果",
        loading: "加载中",
        empty: "无结果",
        error: "预览失败",
        retry: "重试",
        save: "保存",
        unavailable: "菜单不可用",
      },
      "zh-tw": {
        title: "元件庫",
        preview: "預覽",
        results: "結果",
        loading: "載入中",
        empty: "無結果",
        error: "預覽失敗",
        retry: "重試",
        save: "儲存",
        unavailable: "選單無法使用",
      },
      "zh-hk": {
        title: "元件庫",
        preview: "預覽",
        results: "結果",
        loading: "載入中",
        empty: "沒有結果",
        error: "預覽失敗",
        retry: "重試",
        save: "儲存",
        unavailable: "選單無法使用",
      },
    });
    registry.registerNavItem({
      id,
      path,
      section: "main",
      get label() {
        return host.i18n.t("title");
      },
    });
    const { jsx: h, ui } = host;
    registry.registerRoute(path, function Gallery() {
      const { t } = host.i18n.useTranslation();
      const [state, setState] = host.React.useState("results");
      const choices = ["results", "save", "loading", "empty", "error"];
      if (state === "error") choices.unshift("retry");
      const menu: PluginActionMenuProps = {
        label: t("preview"),
        items: choices.map((key) => ({
          id: key,
          label: t(key),
          disabled: key === "save",
          onSelect: () => setState(key === "retry" ? "results" : key),
        })),
      };
      return h(
        "section",
        { style: { padding: "1rem", color: "var(--foreground)", background: "var(--background)" } },
        ui.ActionMenu ? h(ui.ActionMenu, menu) : h("p", null, t("unavailable")),
        h(
          "div",
          { role: "status", style: { marginBlock: "1rem" } },
          state === "loading" && h(ui.Spinner, { "aria-hidden": true }),
          state === "error" &&
            h(ui.Alert, { role: "presentation", variant: "destructive" }, t(state)),
          state === "empty" && h(ui.Empty, null, h(ui.EmptyTitle, null, t(state))),
          (state === "results" || state === "loading") && h("strong", null, t(state)),
        ),
        state === "results" &&
          h(
            "ol",
            { style: { color: "var(--muted-foreground)" } },
            Array.from({ length: 48 }, (_, index) =>
              h(
                "li",
                { key: index, style: { paddingBlock: "0.375rem" } },
                `sample-${index + 1}.ts`,
              ),
            ),
          ),
      );
    });
  },
};
declare const window: { registerKandevPlugin(id: string, plugin: KandevPlugin): void };
window.registerKandevPlugin(id, gallery);
