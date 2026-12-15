/** Theme provider (light/dark/system) without Next.js. */
import { type ReactNode } from "react";
export type Theme = "light" | "dark" | "system";
interface ThemeContextValue {
    theme: Theme;
    setTheme: (t: Theme) => void;
    resolved: "light" | "dark";
}
export declare function ThemeProvider({ children }: {
    children: ReactNode;
}): import("react").JSX.Element;
export declare function useTheme(): ThemeContextValue;
export {};
