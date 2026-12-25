import { Suspense } from "react";
import type { Metadata } from "next";
import { MembersView } from "@/components/workspaces/members-view";

/**
 * Members Settings - the current workspace's members and their roles
 * (Slice 2.3). Inviting, role changes and removal arrive with Slices 2.5
 * and 2.6.
 */
export const metadata: Metadata = { title: "Members" };

export default function MembersSettingsPage() {
  // Suspense: `?invite=1` opens the invite dialog.
  return (
    <Suspense>
      <MembersView />
    </Suspense>
  );
}
