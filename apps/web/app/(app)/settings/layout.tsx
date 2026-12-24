import type { Metadata } from "next";
import { SettingsNav, SettingsTitle } from "@/components/app/settings-nav";

/**
 * Settings Layout - section frame
 *
 * The open section's title, and the section list beside its content.
 */
export const metadata: Metadata = {
  title: { default: "Settings", template: "%s | Vaultly" },
  description: "Profile, two-factor authentication, workspace, and members.",
};

export default function SettingsLayout({ children }: { children: React.ReactNode }) {
  return (
    <div className="mx-auto max-w-6xl">
      <SettingsTitle />
      <div className="mt-8 grid gap-8 lg:grid-cols-[200px_minmax(0,1fr)] lg:gap-12">
        <SettingsNav />
        <div className="min-w-0">{children}</div>
      </div>
    </div>
  );
}
