import type { Metadata } from "next";
import { GroupsView } from "@/components/groups/groups-view";

/** Groups: people who get the same vaults (ADR-090). Owners and admins. */
export const metadata: Metadata = { title: "Groups" };

export default function GroupsPage() {
  return <GroupsView />;
}
