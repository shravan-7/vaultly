import type { Metadata } from "next";
import { Suspense } from "react";
import { WorkspacesView } from "@/components/workspaces/workspaces-view";

export const metadata: Metadata = {
  title: "Workspaces",
  description: "Every workspace you own, with its vaults and secrets.",
};

export default function WorkspacesPage() {
  // WorkspacesView reads ?new=1, which needs a Suspense boundary for the
  // static prerender.
  return (
    <Suspense>
      <WorkspacesView />
    </Suspense>
  );
}
