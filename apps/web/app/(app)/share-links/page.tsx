import { Suspense } from "react";
import type { Metadata } from "next";
import { ShareLinksView } from "@/components/shares/share-links-view";

export const metadata: Metadata = {
  title: "Share links",
  description: "Every share link in the workspace, with views and expiry.",
};

export default function ShareLinksPage() {
  // Suspense: the view reads its status from the URL.
  return (
    <Suspense>
      <ShareLinksView />
    </Suspense>
  );
}
