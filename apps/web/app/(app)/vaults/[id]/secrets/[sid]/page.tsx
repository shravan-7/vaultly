import type { Metadata } from "next";
import { SecretDetail } from "@/components/secrets/secret-detail";

export const metadata: Metadata = { title: "Secret" };

export default async function SecretPage({
  params,
}: {
  params: Promise<{ id: string; sid: string }>;
}) {
  const { id, sid } = await params;
  return <SecretDetail vaultId={id} secretId={sid} />;
}
