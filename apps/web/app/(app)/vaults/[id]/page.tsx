import type { Metadata } from "next";
import { VaultDetail } from "@/components/vaults/vault-detail";

export const metadata: Metadata = { title: "Vault" };

export default async function VaultPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  return <VaultDetail vaultId={id} />;
}
