import { useParams } from "@tanstack/react-router";
import { ImportSecrets } from "@/components/secrets/import-secrets";

export function ImportPage() {
  const { id } = useParams({ from: "/app/vaults/$id/import" });
  return <ImportSecrets key={id} vaultId={id} />;
}
