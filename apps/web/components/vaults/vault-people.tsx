import { useState } from "react";
import { Link } from "@/components/link";
import { usePathname } from "@/lib/navigation";
import { UserPlus } from "lucide-react";
import { GrantDialog } from "@/components/access/grant-dialog";
import { buttonStyles } from "@/components/app";
import { Loading } from "@/components/app/loading";
import { count } from "@/lib/format";
import { initialsFor } from "@/lib/initials";
import { useVaultAccess } from "@/lib/vaults/hooks";
import type { Vault } from "@/types";

const FACES = 4;

/** Who can open the vault, at a glance, and a way to let someone else in. For owners and admins. */
export function VaultPeople({ vault }: { vault: Vault }) {
  const { data, isPending } = useVaultAccess(vault.id, true);
  const pathname = usePathname();
  const [granting, setGranting] = useState(false);
  // Someone with a grant of their own and one through a group is one person.
  const people = data
    ? [...new Map([...data.fullAccess, ...data.grants].map((p) => [p.userId, p])).values()]
    : [];
  return (
    <>
      {isPending && <Loading className="bg-muted mr-1 h-11 w-36 rounded-lg" />}
      {people.length > 0 && (
        <Link
          href={`${pathname}?tab=access`}
          scroll={false}
          className="text-muted-foreground hover:text-foreground mr-1 flex min-h-11 items-center gap-3 text-base transition-colors"
        >
          <span aria-hidden="true" className="flex">
            {people.slice(0, FACES).map((p) => (
              <span
                key={p.userId}
                className="avatar border-background -ml-2 size-10 border-2 text-xs uppercase first:ml-0"
              >
                {initialsFor(p.fullName, p.email)}
              </span>
            ))}
          </span>
          {count(people.length, "person", "people")}
        </Link>
      )}
      <button type="button" className={buttonStyles.outline} onClick={() => setGranting(true)}>
        <UserPlus size={17} strokeWidth={1.75} aria-hidden="true" />
        Share vault
      </button>
      {granting && (
        <GrantDialog
          vault={vault}
          onClose={() => setGranting(false)}
          without={(data?.grants ?? []).map((g) => g.group?.id ?? g.userId)}
        />
      )}
    </>
  );
}
