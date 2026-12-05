import type { Metadata } from "next";
import { AuditLogView } from "@/components/audit/audit-log-view";

export const metadata: Metadata = {
  title: "Audit log",
  description: "The append-only record of every interaction with a secret.",
};

export default function AuditLogPage() {
  return <AuditLogView />;
}
