"use client";

import { Monitor, Moon, Sun } from "lucide-react";
import { useThemeChoice } from "@/hooks/use-theme-choice";
import type { ThemeChoice } from "@/lib/theme-choice";

/**
 * ThemeChoiceControl - System / Light / Dark in one pill
 *
 * A single toggle that shows all three options at once: one bordered
 * control, three segments, the worn one reading in the sage wash.
 * "System" hands the decision to the OS, live; an explicit choice
 * stands until revisited. A radiogroup of buttons — each segment is
 * tabbable and activates with Enter.
 */

export const THEME_OPTIONS: {
  value: ThemeChoice;
  label: string;
  icon: typeof Monitor;
}[] = [
  { value: "system", label: "System", icon: Monitor },
  { value: "light", label: "Light", icon: Sun },
  { value: "dark", label: "Dark", icon: Moon },
];

export function ThemeChoiceControl() {
  const { choice, choose } = useThemeChoice();

  return (
    <div
      role="radiogroup"
      aria-label="Theme"
      className="border-border bg-card inline-flex items-center gap-0.5 rounded-lg border p-0.5"
    >
      {THEME_OPTIONS.map(({ value, label, icon: Icon }) => {
        const active = choice === value;
        return (
          <button
            key={value}
            type="button"
            role="radio"
            aria-checked={active ? true : undefined}
            onClick={() => choose(value)}
            className={`flex h-7 items-center gap-1.5 rounded-md px-2.5 text-[12px] font-medium transition-colors ${
              active
                ? "bg-sage-wash text-sage"
                : "text-muted-foreground hover:bg-muted hover:text-foreground"
            }`}
          >
            <Icon size={12} strokeWidth={1.75} aria-hidden="true" />
            {label}
          </button>
        );
      })}
    </div>
  );
}
