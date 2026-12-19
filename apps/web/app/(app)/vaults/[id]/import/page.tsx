import type { Metadata } from "next";
import { ImportSecrets } from "@/components/secrets/import-secrets";

export const metadata: Metadata = { title: "Import secrets" };

export default async function ImportPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  return <ImportSecrets vaultId={id} />;
}
