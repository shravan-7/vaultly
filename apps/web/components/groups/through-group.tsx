import { Link } from "@/components/link";
import type { VaultGrant } from "@/types";

/** Where a grant came from and is changed, when a group gave it (ADR-090). */
export function ThroughGroup({ group }: { group: NonNullable<VaultGrant["group"]> }) {
  return (
    <span className="text-muted-foreground text-sm">
      Through{" "}
      <Link href={`/settings/groups/${group.id}`} className="text-brand underline">
        {group.name}
      </Link>
    </span>
  );
}
