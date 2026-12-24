"use client";

import { useState } from "react";
import {
  LoadError,
  Modal,
  buttonStyles,
  fieldErrorStyles,
  fieldStyles,
  labelStyles,
  toast,
} from "@/components/app";
import { Loading } from "@/components/app/loading";
import { GRANT_DURATIONS, grantExpiry, type Duration } from "@/lib/access/grants";
import { getErrorMessage } from "@/lib/api-errors";
import { count } from "@/lib/format";
import { useGrantees } from "@/lib/service-accounts/hooks";
import { useAllVaults, useGrantMany } from "@/lib/vaults/hooks";

/** The most the API takes at once. */
const MOST_PEOPLE = 50;
const MOST_VAULTS = 20;

interface Choice {
  id: string;
  name: string;
  detail?: string;
}

/**
 * GrantDialog - give people vaults, one or several of each
 *
 * Opened for a vault or a person, that side is settled and isn't asked.
 */
export function GrantDialog({
  vault,
  person,
  without = [],
  onClose,
}: {
  vault?: { id: string; name: string };
  person?: { id: string; name: string };
  /** Who or what needn't be offered: they have it already. */
  without?: string[];
  onClose: () => void;
}) {
  const people = useGrantees(!person);
  const vaults = useAllVaults();
  const grant = useGrantMany();
  const [who, setWho] = useState<string[]>([]);
  const [what, setWhat] = useState<string[]>([]);
  const [duration, setDuration] = useState<Duration>("7d");
  const [error, setError] = useState<string | null>(null);

  const offer = (choices: Choice[]) => choices.filter((c) => !without.includes(c.id));
  const persons = offer(
    (people.data ?? []).map((p) => ({
      id: p.userId,
      name: p.fullName || p.email,
      detail: `${p.email} · ${p.role}`,
    })),
  );
  const offered = offer((vaults.data ?? []).map((v) => ({ id: v.id, name: v.name })));
  const waiting = (!person && people.isPending) || (!vault && vaults.isPending);
  const failed =
    !person && people.isLoadingError ? people : !vault && vaults.isLoadingError ? vaults : null;
  const none = !waiting && ((!person && persons.length === 0) || (!vault && offered.length === 0));

  const submit = async () => {
    const userIds = person ? [person.id] : who;
    const vaultIds = vault ? [vault.id] : what;
    if (userIds.length === 0) return setError("Choose who to give access to.");
    if (vaultIds.length === 0) return setError("Choose a vault.");
    setError(null);
    try {
      const done = await grant.mutateAsync({ userIds, vaultIds, expiresAt: grantExpiry(duration) });
      const to = person?.name ?? persons.find((p) => p.id === who[0])?.name;
      const opens = vault?.name ?? offered.find((v) => v.id === what[0])?.name;
      toast.success(
        "Access granted",
        `${userIds.length > 1 ? count(userIds.length, "person", "people") : to} can open ${
          vaultIds.length > 1 ? count(vaultIds.length, "vault") : opens
        }.${done.already > 0 ? " Access someone had already stays as it was." : ""}`,
      );
      onClose();
    } catch (err) {
      setError(getErrorMessage(err));
    }
  };

  return (
    <Modal
      open
      onOpenChange={(open) => !open && !grant.isPending && onClose()}
      title={
        vault
          ? `Grant access to ${vault.name}`
          : person
            ? `Give ${person.name} access`
            : "Grant access"
      }
      description="They can do in a vault what their role allows: viewers see secrets without their values."
    >
      {waiting ? (
        <Loading className="bg-muted h-40 rounded-lg" />
      ) : failed ? (
        <LoadError what="who and what to choose from" onRetry={() => void failed.refetch()} />
      ) : none ? (
        <p className="text-muted-foreground text-[14px]">
          {!person && persons.length === 0
            ? "There's nobody to add: owners and admins open every vault, and everyone else has access."
            : "There's no other vault to give."}
        </p>
      ) : (
        <form
          onSubmit={(event) => {
            event.preventDefault();
            void submit();
          }}
          className="space-y-5"
        >
          {!person && (
            <Choose
              legend="Who"
              choices={persons}
              chosen={who}
              onChange={setWho}
              most={MOST_PEOPLE}
            />
          )}
          {!vault && (
            <Choose
              legend="Vaults"
              choices={offered}
              chosen={what}
              onChange={setWhat}
              most={MOST_VAULTS}
            />
          )}
          <div>
            <label htmlFor="grant-duration" className={labelStyles}>
              For
            </label>
            <select
              id="grant-duration"
              value={duration}
              onChange={(e) => setDuration(e.target.value as Duration)}
              className={`${fieldStyles} mt-2`}
            >
              {GRANT_DURATIONS.map((d) => (
                <option key={d.value} value={d.value}>
                  {d.label}
                </option>
              ))}
            </select>
          </div>
          {error && (
            <p role="alert" className={fieldErrorStyles}>
              {error}
            </p>
          )}
          <div className="flex justify-end gap-3">
            <button
              type="button"
              className={buttonStyles.outline}
              onClick={onClose}
              disabled={grant.isPending}
            >
              Cancel
            </button>
            <button type="submit" className={buttonStyles.primary} disabled={grant.isPending}>
              {grant.isPending ? "Granting…" : "Grant access"}
            </button>
          </div>
        </form>
      )}
    </Modal>
  );
}

/** Any number from a list, with a search once it's long. */
function Choose({
  legend,
  choices,
  chosen,
  onChange,
  most,
}: {
  legend: string;
  choices: Choice[];
  chosen: string[];
  onChange: (ids: string[]) => void;
  most: number;
}) {
  const [find, setFind] = useState("");
  const wanted = find.trim().toLowerCase();
  const shown = choices.filter((c) => `${c.name} ${c.detail ?? ""}`.toLowerCase().includes(wanted));
  return (
    <fieldset>
      <legend className={labelStyles}>
        {legend}
        {chosen.length > 0 && (
          <span className="text-muted-foreground"> · {chosen.length} chosen</span>
        )}
      </legend>
      {choices.length > 8 && (
        <input
          type="search"
          autoComplete="off"
          aria-label={`Find in ${legend.toLowerCase()}`}
          placeholder="Find"
          value={find}
          onChange={(e) => setFind(e.target.value)}
          className={`${fieldStyles} mt-2`}
        />
      )}
      <ul className="border-border divide-border-subtle mt-2 max-h-52 divide-y overflow-y-auto rounded-lg border">
        {shown.map((c) => {
          const on = chosen.includes(c.id);
          return (
            <li key={c.id}>
              <label className="hover:bg-muted flex cursor-pointer items-center gap-3 px-3 py-2 text-[14px]">
                <input
                  type="checkbox"
                  checked={on}
                  disabled={!on && chosen.length >= most}
                  onChange={() =>
                    onChange(on ? chosen.filter((id) => id !== c.id) : [...chosen, c.id])
                  }
                />
                <span className="min-w-0">
                  <span className="text-foreground block truncate">{c.name}</span>
                  {c.detail && (
                    <span className="text-muted-foreground block truncate text-[13px]">
                      {c.detail}
                    </span>
                  )}
                </span>
              </label>
            </li>
          );
        })}
        {shown.length === 0 && (
          <li className="text-muted-foreground px-3 py-2 text-[13px]">Nothing matches.</li>
        )}
      </ul>
    </fieldset>
  );
}
