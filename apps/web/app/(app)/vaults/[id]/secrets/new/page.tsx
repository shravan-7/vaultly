import type { Metadata } from "next";
import { NewSecret } from "@/components/secrets/secret-editor";

export const metadata: Metadata = { title: "New secret" };

export default async function NewSecretPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  return <NewSecret vaultId={id} />;
}
