import type { Metadata } from "next";
import { SourceFooter } from "@/components/source-footer";
import { InviteView } from "@/components/workspaces/invite-view";

/**
 * Invite Page - where a workspace invitation's link lands (Slice 2.5)
 *
 * Outside the (app) shell so a signed-out invitee can read it. The
 * single-use token rides in the URL fragment; the page is never indexed
 * and sends no referrer.
 */
export const metadata: Metadata = {
  title: "Workspace invitation",
  robots: { index: false, follow: false },
  referrer: "no-referrer",
};

export default function InvitePage() {
  return (
    <div className="bg-background text-foreground flex min-h-screen flex-col font-sans antialiased">
      <main id="main" className="flex flex-1 items-center justify-center px-4 py-12">
        <InviteView />
      </main>
      <SourceFooter />
    </div>
  );
}
