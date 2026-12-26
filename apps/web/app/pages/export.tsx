import { useParams } from "@tanstack/react-router";
import { ExportDownload } from "@/components/vaults/export-download";
import { useSearchParams } from "@/lib/navigation";

/** Where the "your export is ready" email leads (Slice 6.6). */
export function ExportPage() {
  const { id, exportId } = useParams({ from: "/app/vaults/$id/exports/$exportId" });
  const workspace = useSearchParams().get("workspace") ?? undefined;
  return <ExportDownload key={exportId} vaultId={id} exportId={exportId} workspaceId={workspace} />;
}
