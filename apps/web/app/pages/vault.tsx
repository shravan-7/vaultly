import { useParams } from "@tanstack/react-router";
import { VaultDetail } from "@/components/vaults/vault-detail";

export function VaultPage() {
  const { id } = useParams({ from: "/app/vaults/$id" });
  return <VaultDetail key={id} vaultId={id} />;
}
