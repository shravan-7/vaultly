import type { Metadata } from "next";
import { HealthView } from "@/components/secrets/health-view";

export const metadata: Metadata = {
  title: "Health",
  description: "Secrets whose values are overdue to change, reused, weak or old.",
};

export default function SecretHealthPage() {
  return <HealthView />;
}
