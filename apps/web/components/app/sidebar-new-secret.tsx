import { useParams, usePathname } from "@/lib/navigation";
import { NewSecret } from "@/components/secrets/new-secret";
import { useVault } from "@/lib/vaults/hooks";
import { useCurrentWorkspace } from "@/lib/workspace/hooks";
import { useCan } from "@/lib/workspace/permissions";

/** "New secret", from any page: in the vault that's open, or asking which. */
export function SidebarNewSecret({ compact = false }: { compact?: boolean }) {
  const allowed = useCan();
  const { isPending } = useCurrentWorkspace();
  const { id } = useParams<{ id?: string }>();
  const inVault = usePathname().startsWith("/vaults/") && id !== undefined;
  // Most may add one: its place is held until the role is known.
  if (isPending) return <div aria-hidden="true" className="h-11 shrink-0" />;
  if (!allowed("edit_secrets")) return null;
  return inVault ? <InVault id={id} compact={compact} /> : <NewSecret compact={compact} wide />;
}

function InVault({ id, compact }: { id: string; compact: boolean }) {
  const { data: vault, isError } = useVault(id);
  // In this vault from the first moment, unless it turns out they can't open it.
  const closed = isError || vault?.access === "none";
  return <NewSecret vault={closed ? undefined : { id }} compact={compact} wide />;
}
