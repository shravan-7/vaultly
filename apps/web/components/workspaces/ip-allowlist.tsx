"use client";

import { useState } from "react";
import {
  LoadError,
  buttonStyles,
  fieldErrorStyles,
  fieldStyles,
  labelStyles,
  toast,
} from "@/components/app";
import { getErrorField, getErrorMessage } from "@/lib/api-errors";
import { useIPAllowlist, useSetIPAllowlist } from "@/lib/workspace/hooks";
import { addRange, parseRanges } from "@/lib/workspace/ip-ranges";
import type { IPAllowlist, Workspace } from "@/types";
import { Loading } from "@/components/app/loading";

/**
 * IPAllowlistSettings - where the workspace may be used from (Slice 12.3)
 *
 * The owner edits it; admins see it. People and service accounts have a list
 * each, and an empty one means anywhere.
 */
export function IPAllowlistSettings({
  workspace,
  editable,
}: {
  workspace: Workspace;
  editable: boolean;
}) {
  const { data, isPending, isLoadingError, refetch } = useIPAllowlist(workspace.id);
  return (
    <section aria-labelledby="ws-ips" className="border-border rounded-sm border">
      <header className="border-border border-b px-5 py-4">
        <h2 id="ws-ips" className="text-foreground text-[15px] font-semibold">
          IP allowlist
        </h2>
        <p className="text-muted-foreground mt-1 max-w-[64ch] text-[13.5px] leading-relaxed">
          Limit where this workspace can be used from. An empty list means anywhere. Share links
          still open from any address: they’re for people outside your team.
        </p>
      </header>
      <div className="p-5">
        {isPending ? (
          <Loading className="bg-muted h-32 rounded-sm" />
        ) : isLoadingError ? (
          <LoadError what="the IP allowlist" onRetry={() => void refetch()} />
        ) : (
          <IPAllowlistForm
            // Keyed so a list changed elsewhere, or as the server wrote it, replaces the text.
            key={JSON.stringify([data.people, data.serviceAccounts])}
            workspaceId={workspace.id}
            allowlist={data}
            editable={editable}
          />
        )}
      </div>
    </section>
  );
}

function IPAllowlistForm({
  workspaceId,
  allowlist,
  editable,
}: {
  workspaceId: string;
  allowlist: IPAllowlist;
  editable: boolean;
}) {
  const save = useSetIPAllowlist(workspaceId);
  const [people, setPeople] = useState(allowlist.people.join("\n"));
  const [serviceAccounts, setServiceAccounts] = useState(allowlist.serviceAccounts.join("\n"));
  const [error, setError] = useState<{ message: string; field: string | null } | null>(null);
  const next = { people: parseRanges(people), serviceAccounts: parseRanges(serviceAccounts) };
  const changed =
    next.people.join() !== allowlist.people.join() ||
    next.serviceAccounts.join() !== allowlist.serviceAccounts.join();

  const onSubmit = async (event: React.FormEvent) => {
    event.preventDefault();
    setError(null);
    try {
      const saved = await save.mutateAsync(next);
      setPeople(saved.people.join("\n"));
      setServiceAccounts(saved.serviceAccounts.join("\n"));
      toast.success("IP allowlist saved");
    } catch (err) {
      setError({ message: getErrorMessage(err), field: getErrorField(err) });
    }
  };

  const list = (
    id: string,
    field: keyof typeof next,
    label: string,
    value: string,
    set: (text: string) => void,
  ) => (
    <div>
      <label htmlFor={id} className={labelStyles}>
        {label}
      </label>
      <textarea
        id={id}
        rows={4}
        spellCheck={false}
        autoComplete="off"
        value={value}
        onChange={(event) => set(event.target.value)}
        readOnly={!editable}
        disabled={save.isPending}
        placeholder="Anywhere"
        aria-invalid={error?.field === field ? true : undefined}
        aria-describedby={error?.field === field ? "ws-ips-help ws-ips-error" : "ws-ips-help"}
        className={`${fieldStyles} mt-2 h-auto py-2 font-mono text-[13px]`}
      />
    </div>
  );

  return (
    <form onSubmit={onSubmit} noValidate className="space-y-5">
      <div className="grid gap-5 sm:grid-cols-2">
        {list("ws-ips-people", "people", "People", people, setPeople)}
        {list(
          "ws-ips-accounts",
          "serviceAccounts",
          "Service accounts",
          serviceAccounts,
          setServiceAccounts,
        )}
      </div>
      <p id="ws-ips-help" className="text-faint text-[13px]">
        One address or range per line, like 203.0.113.0/24 or 2001:db8::/32. You’re connecting from{" "}
        <span className="text-foreground font-mono tabular-nums">
          {allowlist.yourIp || "an unknown address"}
        </span>
        .{!editable && " Only the owner can change these."}
      </p>
      {error && (
        <p id="ws-ips-error" role="alert" className={fieldErrorStyles}>
          {error.message}
        </p>
      )}
      {editable && (
        <div className="flex flex-wrap gap-3">
          <button
            type="submit"
            className={buttonStyles.primary}
            disabled={!changed || save.isPending}
          >
            {save.isPending ? "Saving…" : "Save allowlist"}
          </button>
          {allowlist.yourIp && (
            <button
              type="button"
              className={buttonStyles.ghost}
              onClick={() => setPeople(addRange(people, allowlist.yourIp))}
            >
              Add my address
            </button>
          )}
        </div>
      )}
    </form>
  );
}
