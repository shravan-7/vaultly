import type { Metadata } from "next";
import { WebhooksView } from "@/components/webhooks/webhooks-view";

/** Where the workspace's events are sent (Slice 10.2). Owners and admins. */
export const metadata: Metadata = { title: "Webhooks" };

export default function WebhooksSettingsPage() {
  return <WebhooksView />;
}
