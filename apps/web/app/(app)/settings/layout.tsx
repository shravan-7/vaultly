import type { Metadata } from "next";
import { PageHeader } from "@/components/app";
import { SettingsNav } from "@/components/app/settings-nav";

/**
 * Settings Layout - section frame
 *
 * One header for the whole area and the section list beside the
 * content; each section page opens into the frame on the right.
 */
export const metadata: Metadata = {
  title: { default: "Settings", template: "%s | Vaultly" },
  description: "Profile, two-factor authentication, workspace, and members.",
};

export default function SettingsLayout({ children }: { children: React.ReactNode }) {
  return (
    <div className="mx-auto max-w-5xl">
      <PageHeader
        title="Settings"
        description="Your account and your workspace: who you are, how you sign in, and who belongs."
      />
      <div className="mt-8 grid gap-8 lg:grid-cols-[200px_minmax(0,1fr)]">
        <SettingsNav />
        <div className="min-w-0">{children}</div>
      </div>
    </div>
  );
}
