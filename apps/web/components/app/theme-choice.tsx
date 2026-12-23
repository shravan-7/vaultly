import { Monitor, Moon, Sun } from "lucide-react";
import type { ThemeChoice } from "@/lib/theme-choice";

/** The themes to choose from, as the user menu lists them. */
export const THEME_OPTIONS: {
  value: ThemeChoice;
  label: string;
  icon: typeof Monitor;
}[] = [
  { value: "system", label: "System", icon: Monitor },
  { value: "light", label: "Light", icon: Sun },
  { value: "dark", label: "Dark", icon: Moon },
];
