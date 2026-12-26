import { useParams } from "@tanstack/react-router";
import { WebhookDetailView } from "@/components/webhooks/webhook-detail";

export function WebhookPage() {
  const { id } = useParams({ from: "/app/settings/webhooks/$id" });
  return <WebhookDetailView key={id} id={id} />;
}
