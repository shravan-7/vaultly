import type { Metadata } from "next";
import { ExportDownload } from "@/components/vaults/export-download";

export const metadata: Metadata = { title: "Export" };

/** Where the "your export is ready" email leads (Slice 6.6). */
export default async function ExportPage({
  params,
  searchParams,
}: {
  params: Promise<{ id: string; exportId: string }>;
  searchParams: Promise<{ workspace?: string }>;
}) {
  const { id, exportId } = await params;
  const { workspace } = await searchParams;
  return <ExportDownload vaultId={id} exportId={exportId} workspaceId={workspace} />;
}
