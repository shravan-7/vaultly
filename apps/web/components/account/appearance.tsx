"use client";

import { useId } from "react";
import { RadioOption } from "@/components/app/radio-option";
import { THEME_OPTIONS } from "@/components/app/theme-choice";
import { useThemeChoice } from "@/hooks/use-theme-choice";

/** The theme, kept in this browser. The user menu has the same choice. */
export function Appearance() {
  const name = useId();
  const { choice, choose } = useThemeChoice();
  return (
    <section aria-labelledby="appearance" className="border-border bg-card rounded-xl border">
      <header className="border-border border-b px-5 py-4">
        <h2 id="appearance" className="text-foreground text-[15px] font-semibold">
          Appearance
        </h2>
        <p className="text-muted-foreground mt-0.5 text-[13px]">
          For this browser only. System follows your device.
        </p>
      </header>
      <div role="radiogroup" aria-labelledby="appearance" className="flex flex-wrap gap-3 p-5">
        {THEME_OPTIONS.map(({ value, label, icon: Icon }) => (
          <RadioOption
            key={value}
            name={name}
            checked={choice === value}
            onSelect={() => choose(value)}
            className={`flex h-10 items-center gap-2 rounded-lg border px-4 text-[13px] font-medium transition-colors ${
              choice === value
                ? "border-sage bg-sage-wash text-sage"
                : "border-field text-foreground hover:bg-muted"
            }`}
          >
            <Icon size={15} strokeWidth={1.75} aria-hidden="true" />
            {label}
          </RadioOption>
        ))}
      </div>
    </section>
  );
}
