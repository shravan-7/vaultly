import Link from "next/link";
import type { VaultGrant } from "@/types";

/** Where a grant came from and is changed, when a group gave it (ADR-090). */
export function ThroughGroup({ group }: { group: NonNullable<VaultGrant["group"]> }) {
  return (
    <span className="text-muted-foreground text-[13px]">
      Through{" "}
      <Link href={`/settings/groups/${group.id}`} className="text-sage underline">
        {group.name}
      </Link>
    </span>
  );
}
