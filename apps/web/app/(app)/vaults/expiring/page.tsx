import type { Metadata } from "next";
import { ExpiringView } from "@/components/secrets/expiring-view";

export const metadata: Metadata = {
  title: "Expiring secrets",
  description: "Secrets that expire soon, or already have.",
};

export default function ExpiringPage() {
  return <ExpiringView />;
}
