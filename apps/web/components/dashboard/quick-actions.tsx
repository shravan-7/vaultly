"use client";

import { NewSecret } from "@/components/secrets/new-secret";
import { AskSecretButton } from "@/components/shares/ask-secret-dialog";
import { useSidebarVaults } from "@/lib/vaults/hooks";

/** Asking someone for a secret without going to a vault first; and on a small screen, adding one. */
export function QuickActions() {
  const { data } = useSidebarVaults();
  if (!data || data.vaults.length === 0) return null;
  return (
    <div className="flex flex-wrap gap-2">
      <AskSecretButton label="Ask for a secret" />
      <NewSecret className="lg:hidden" />
    </div>
  );
}
