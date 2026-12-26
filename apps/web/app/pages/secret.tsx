import { useParams } from "@tanstack/react-router";
import { SecretDetail } from "@/components/secrets/secret-detail";

export function SecretPage() {
  const { id, sid } = useParams({ from: "/app/vaults/$id/secrets/$sid" });
  return <SecretDetail key={sid} vaultId={id} secretId={sid} />;
}
