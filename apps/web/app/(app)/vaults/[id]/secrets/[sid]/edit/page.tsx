import type { Metadata } from "next";
import { EditSecret } from "@/components/secrets/secret-editor";

export const metadata: Metadata = { title: "Edit secret" };

export default async function EditSecretPage({
  params,
}: {
  params: Promise<{ id: string; sid: string }>;
}) {
  const { id, sid } = await params;
  return <EditSecret vaultId={id} secretId={sid} />;
}
