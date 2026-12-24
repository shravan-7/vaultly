import { PublicShareView } from "@/components/shares/public-share-view";

/** Opens a link made before tokens moved to the fragment (ADR-086). */
export default async function OldShareLinkPage({ params }: { params: Promise<{ token: string }> }) {
  const { token } = await params;
  return <PublicShareView token={token} />;
}
