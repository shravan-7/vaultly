import type { Metadata } from "next";
import { AccessRequestsView } from "@/components/access/access-requests-view";

/**
 * Access requests (Slice 3.2): the queue owners and admins decide, and
 * everyone's own requests.
 */
export const metadata: Metadata = {
  title: "Access requests",
  description: "Access requests you submitted, and the queue awaiting a decision.",
};

export default function AccessRequestsPage() {
  return <AccessRequestsView />;
}
