import { Suspense } from "react";
import type { Metadata } from "next";
import { AccessView } from "@/components/access/access-view";

/**
 * Access (Slice 3.4): the workspace's grants for owners and admins, and
 * everyone's own access. Suspense: the overview reads its filters from the
 * URL (?userId=, ?vaultId=).
 */
export const metadata: Metadata = {
  title: "Access",
  description: "Who can open which vaults, and until when.",
};

export default function AccessPage() {
  return (
    <Suspense>
      <AccessView />
    </Suspense>
  );
}
