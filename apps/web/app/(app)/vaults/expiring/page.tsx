import { Suspense } from "react";
import type { Metadata } from "next";
import { ExpiringView } from "@/components/secrets/expiring-view";

export const metadata: Metadata = {
  title: "Expiring secrets",
  description: "Secrets that expire soon, or already have.",
};

export default function ExpiringPage() {
  // Suspense: the view reads its status from the URL.
  return (
    <Suspense>
      <ExpiringView />
    </Suspense>
  );
}
