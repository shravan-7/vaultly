import { Suspense } from "react";
import type { Metadata } from "next";
import { KnownSecretsView } from "@/components/audit/known-secrets-view";

export const metadata: Metadata = {
  title: "What someone knows",
  description: "The secrets to change when someone leaves.",
};

export default function KnownSecretsPage() {
  return (
    // Who it's about is in the URL.
    <Suspense>
      <KnownSecretsView />
    </Suspense>
  );
}
