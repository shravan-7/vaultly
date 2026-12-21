import type { Metadata } from "next";
import { InstanceAuditLog } from "@/components/admin/instance-audit-log";

export const metadata: Metadata = { title: "Audit log · Instance admin" };

export default function AdminAuditPage() {
  return <InstanceAuditLog />;
}
