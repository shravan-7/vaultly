import type { Metadata } from "next";
import { PageStub } from "@/components/app";

/**
 * Access Requests Page
 *
 * Shows submitted access requests and their status for members.
 * Admins see pending requests to approve/reject.
 *
 * TODO: Implement access requests with:
 * - List of submitted requests with status
 * - Request approval/rejection for admins
 * - TTL grant configuration on approval
 */
export const metadata: Metadata = {
  title: "Access requests",
  description: "Access requests you submitted, and the queue awaiting a decision.",
};

export default function AccessRequestsPage() {
  return (
    <PageStub
      title="Access requests"
      description="Nobody reads a secret without a grant that names them. Members see the requests they submitted; admins see the queue and decide."
      planned={[
        "Submitted requests with status",
        "Admin approval and rejection",
        "TTL grant configuration on approval",
      ]}
    />
  );
}
