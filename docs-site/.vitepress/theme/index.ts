import type { DefaultTheme } from "vitepress";
import DefaultTheme from "vitepress/theme";
import WidgetPreview from "./WidgetPreview.vue";
import "./custom.css";

export default {
  extends: DefaultTheme,
  enhanceApp({ app }: { app: any }) {
    app.component("WidgetPreview", WidgetPreview);
  },
} satisfies DefaultTheme.Theme;
