import type { Metadata } from "next";
import { ServiceAccountDetailView } from "@/components/service-accounts/service-account-detail";

/** One service account: its role and tokens (Slice 8.1). */
export const metadata: Metadata = { title: "Service account" };

export default async function ServiceAccountPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  return <ServiceAccountDetailView id={id} />;
}
