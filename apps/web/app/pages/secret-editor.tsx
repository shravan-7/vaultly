import { useParams } from "@tanstack/react-router";
import { EditSecret, NewSecret } from "@/components/secrets/secret-editor";

export function NewSecretPage() {
  const { id } = useParams({ from: "/app/vaults/$id/secrets/new" });
  return <NewSecret key={id} vaultId={id} />;
}

export function EditSecretPage() {
  const { id, sid } = useParams({ from: "/app/vaults/$id/secrets/$sid/edit" });
  return <EditSecret key={sid} vaultId={id} secretId={sid} />;
}
