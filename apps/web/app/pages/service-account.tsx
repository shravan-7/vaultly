import { useParams } from "@tanstack/react-router";
import { ServiceAccountDetailView } from "@/components/service-accounts/service-account-detail";

export function ServiceAccountPage() {
  const { id } = useParams({ from: "/app/settings/service-accounts/$id" });
  return <ServiceAccountDetailView key={id} id={id} />;
}
