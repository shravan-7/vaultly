import { PublicShareView } from "@/components/shares/public-share-view";
import { useParams } from "@tanstack/react-router";

/** /share/<token>: links made before the token moved behind the # (ADR-086). */
export function OldSharePage() {
  const { token } = useParams({ from: "/public/share/$token" });
  return <PublicShareView key={token} token={token} />;
}
