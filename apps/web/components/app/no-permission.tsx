import { ShieldOff } from "lucide-react";
import { EmptyState } from "./empty-state";

/**
 * NoPermission - what a page shows a role that can't use it (ADR-042)
 *
 * Navigation already hides these pages from such roles; this covers a
 * typed or bookmarked URL. The API refuses the data either way.
 */
export function NoPermission({ what, who }: { what: string; who: string }) {
  return (
    <EmptyState
      icon={ShieldOff}
      title="Not available to your role"
      description={`${what} is for ${who}. Ask the workspace owner if you need access.`}
    />
  );
}
