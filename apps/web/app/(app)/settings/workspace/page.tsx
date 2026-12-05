import type { Metadata } from "next";
import { WorkspaceSettings } from "@/components/workspaces/workspace-settings";

/**
 * Workspace Settings - the current workspace's name and address, and the
 * delete action.
 */
export const metadata: Metadata = { title: "Workspace" };

export default function WorkspaceSettingsPage() {
  return <WorkspaceSettings />;
}
