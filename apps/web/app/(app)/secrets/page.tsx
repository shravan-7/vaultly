import { Suspense } from "react";
import type { Metadata } from "next";
import { SecretsView } from "@/components/secrets/secrets-view";

export const metadata: Metadata = {
  title: "All secrets",
  description: "Every secret you can open, from all the vaults.",
};

export default function SecretsPage() {
  // Suspense: the list reads its filters from the URL.
  return (
    <Suspense>
      <SecretsView />
    </Suspense>
  );
}
