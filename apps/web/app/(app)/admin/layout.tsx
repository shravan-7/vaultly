import type { Metadata } from "next";
import { PageHeader } from "@/components/app";
import { AdminNav, AdminOnly } from "@/components/admin/admin-frame";

/**
 * Admin Layout - the instance's admin area (Slice 9.3)
 *
 * For instance admins: the accounts on this Vaultly, the settings in
 * effect with the worker's health, and the instance audit log. Being an
 * admin opens no workspace: secrets stay with their workspaces.
 */
export const metadata: Metadata = {
  title: { default: "Instance admin", template: "%s | Vaultly" },
  description: "Accounts, settings and the audit log of this Vaultly instance.",
};

export default function AdminLayout({ children }: { children: React.ReactNode }) {
  return (
    <div className="mx-auto max-w-6xl">
      <PageHeader
        title="Instance admin"
        description="Everyone with an account on this Vaultly, and how it's running. No workspace's secrets are visible here."
      />
      <AdminOnly>
        <div className="mt-8 grid gap-8 lg:grid-cols-[180px_minmax(0,1fr)]">
          <AdminNav />
          <div className="min-w-0">{children}</div>
        </div>
      </AdminOnly>
    </div>
  );
}
