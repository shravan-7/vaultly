"use client";

import { useDeferredValue, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Plus } from "lucide-react";
import { LoadError, Modal, buttonStyles, fieldStyles, labelStyles } from "@/components/app";
import { NO_FILTERS } from "@/lib/secrets/filters";
import { secretTypeSpec } from "@/lib/secrets/types";
import { useCurrentWorkspace, workspaceScopedKey } from "@/lib/workspace/hooks";
import { secretService, type SecretSearchResult } from "@/services/secrets";
import { ShareDialog } from "./share-dialog";

/** "New link": asks which secret, then makes a link to it as the secret's own page does. */
export function NewLink() {
  const [asking, setAsking] = useState(false);
  const [secret, setSecret] = useState<SecretSearchResult | null>(null);
  return (
    <>
      <button type="button" className={buttonStyles.primary} onClick={() => setAsking(true)}>
        <Plus size={15} strokeWidth={2} aria-hidden="true" />
        New link
      </button>
      {/* Mounted while open, so each starts empty. */}
      {asking && (
        <Choose
          onClose={() => setAsking(false)}
          onChoose={(s) => {
            setAsking(false);
            setSecret(s);
          }}
        />
      )}
      {secret && (
        <ShareDialog
          vaultId={secret.vaultId}
          secret={secret}
          open
          onOpenChange={(open) => !open && setSecret(null)}
        />
      )}
    </>
  );
}

function Choose({
  onClose,
  onChoose,
}: {
  onClose: () => void;
  onChoose: (secret: SecretSearchResult) => void;
}) {
  const { current } = useCurrentWorkspace();
  const [find, setFind] = useState("");
  const search = useDeferredValue(find.trim());
  const query = useQuery({
    queryKey: workspaceScopedKey(current?.id, "secrets", "to-share", search),
    // An expired one can't be shared.
    queryFn: () =>
      secretService.search({ ...NO_FILTERS, q: search, statuses: ["active"] }, undefined, 20),
    enabled: !!current,
    placeholderData: (before) => before,
  });
  const secrets = query.data?.results ?? [];
  return (
    <Modal
      open
      onOpenChange={(open) => !open && onClose()}
      title="New link"
      description="Choose the secret. The link opens only that one, for someone without an account."
    >
      <label htmlFor="share-which" className={labelStyles}>
        Secret
      </label>
      <input
        id="share-which"
        type="search"
        autoComplete="off"
        autoFocus
        placeholder="Find by name, description or tag"
        value={find}
        onChange={(event) => setFind(event.target.value)}
        className={`${fieldStyles} mt-2`}
      />
      <div className="mt-3">
        {query.isLoadingError ? (
          <LoadError what="your secrets" onRetry={() => void query.refetch()} />
        ) : (
          <ul
            aria-label="Secrets to share"
            className="border-border divide-border-subtle max-h-72 divide-y overflow-y-auto rounded-lg border"
          >
            {secrets.map((s) => (
              <li key={s.id}>
                <button
                  type="button"
                  className="hover:bg-muted block w-full px-3 py-2 text-left text-[14px]"
                  onClick={() => onChoose(s)}
                >
                  <span className="text-foreground block truncate">{s.label}</span>
                  <span className="text-muted-foreground block truncate text-[13px]">
                    {secretTypeSpec(s.type).label} in {s.vaultName}
                  </span>
                </button>
              </li>
            ))}
            {secrets.length === 0 && (
              <li className="text-muted-foreground px-3 py-2 text-[13px]">
                {query.isPending ? "Looking…" : "Nothing matches."}
              </li>
            )}
          </ul>
        )}
      </div>
    </Modal>
  );
}
