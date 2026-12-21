import type { Metadata } from "next";
import { InstanceOverview } from "@/components/admin/instance-overview";

export const metadata: Metadata = { title: "Instance · Instance admin" };

export default function AdminInstancePage() {
  return <InstanceOverview />;
}
