import { Moon, Sun } from "lucide-react";

import { useI18n } from "@/i18n";
import { useThemeContext } from "@/themes/context";

export function ThemeToggle({ className = "h-11 w-11 rounded-lg" }: { className?: string }) {
  const { effectiveMode, setMode } = useThemeContext();
  const { t } = useI18n();
  const isDark = effectiveMode === "dark";
  const label = isDark ? t("切换到浅色模式") : t("切换到深色模式");
  const Icon = isDark ? Sun : Moon;

  return (
    <button
      aria-label={label}
      className={`flex shrink-0 items-center justify-center text-muted-data transition-[color,background-color,scale] duration-150 hover:bg-default-200/60 hover:text-foreground motion-safe:active:scale-95 dark:hover:bg-default-100 ${className}`}
      title={label}
      type="button"
      onClick={() => setMode(isDark ? "light" : "dark")}
    >
      <Icon aria-hidden className="h-4 w-4" strokeWidth={1.75} />
    </button>
  );
}
