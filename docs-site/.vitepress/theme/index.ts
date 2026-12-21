import type { DefaultTheme, EnhanceAppContext } from "vitepress";
import DefaultTheme from "vitepress/theme";
import WidgetPreview from "./WidgetPreview.vue";
import Layout from "./Layout.vue";
import "./custom.css";

export default {
  extends: DefaultTheme,
  Layout,
  enhanceApp({ app }: EnhanceAppContext) {
    app.component("WidgetPreview", WidgetPreview);
  },
} satisfies DefaultTheme.Theme;
