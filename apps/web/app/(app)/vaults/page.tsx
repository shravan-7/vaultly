import { Suspense } from "react";
import type { Metadata } from "next";
import { VaultsView } from "@/components/vaults/vaults-view";

export const metadata: Metadata = {
  title: "Vaults",
  description: "The vaults in your current workspace.",
};

export default function VaultsPage() {
  // Suspense: the list reads its sort from the URL.
  return (
    <Suspense>
      <VaultsView />
    </Suspense>
  );
}
