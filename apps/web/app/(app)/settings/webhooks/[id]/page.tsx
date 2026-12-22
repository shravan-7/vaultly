import type { Metadata } from "next";
import { WebhookDetailView } from "@/components/webhooks/webhook-detail";

/** One webhook: its events and latest deliveries (Slice 10.2). */
export const metadata: Metadata = { title: "Webhook" };

export default async function WebhookPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  return <WebhookDetailView id={id} />;
}
