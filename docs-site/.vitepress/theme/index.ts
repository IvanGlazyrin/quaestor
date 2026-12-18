import type { DefaultTheme, EnhanceAppContext } from "vitepress";
import DefaultTheme from "vitepress/theme";
import WidgetPreview from "./WidgetPreview.vue";
import HomeShowcase from "./HomeShowcase.vue";
import "./custom.css";

export default {
  extends: DefaultTheme,
  enhanceApp({ app }: EnhanceAppContext) {
    app.component("WidgetPreview", WidgetPreview);
    app.component("HomeShowcase", HomeShowcase);
  },
} satisfies DefaultTheme.Theme;
