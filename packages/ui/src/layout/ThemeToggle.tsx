/** Cycles light → dark → system theme. */
import { Monitor, Moon, Sun } from "lucide-react";
import { Button } from "@/components/ui/button";
import { useT } from "@/lib/i18n";
import type { Theme } from "./theme";

export function ThemeToggle({ theme, setTheme }: { theme: Theme; setTheme: (t: Theme) => void }) {
  const t = useT();
  const next: Theme = theme === "light" ? "dark" : theme === "dark" ? "system" : "light";
  const IconCmp = theme === "light" ? Sun : theme === "dark" ? Moon : Monitor;
  return (
    <Button variant="ghost" size="icon" onClick={() => setTheme(next)} aria-label={t("theme.toggle")}>
      <IconCmp className="size-4" />
    </Button>
  );
}
