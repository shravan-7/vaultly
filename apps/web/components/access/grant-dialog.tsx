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
import { useGroupActions, useGroups } from "@/lib/groups/hooks";
import { useGrantees } from "@/lib/service-accounts/hooks";
import { useAllVaults, useGrantMany } from "@/lib/vaults/hooks";

/** The most the API takes at once. */
const MOST_PEOPLE = 50;
const MOST_VAULTS = 20;

const GROUP_KEEPS = "A group keeps the vault until you take it away.";

interface Choice {
  id: string;
  name: string;
  detail?: string;
}

/**
 * GrantDialog - give people and groups vaults, one or several of each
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
  const groups = useGroups(!person);
  const vaults = useAllVaults();
  const grant = useGrantMany();
  const { add } = useGroupActions();
  const busy = grant.isPending || add.isPending;
  const [who, setWho] = useState<string[]>([]);
  const [what, setWhat] = useState<string[]>([]);
  const [duration, setDuration] = useState<Duration>("7d");
  const [error, setError] = useState<string | null>(null);

  const offer = (choices: Choice[]) => choices.filter((c) => !without.includes(c.id));
  const teams = offer(
    (groups.data ?? []).map((g) => ({
      id: g.id,
      name: g.name,
      detail: `group · ${count(g.memberCount, "person", "people")}`,
    })),
  );
  const persons = offer(
    (people.data ?? []).map((p) => ({
      id: p.userId,
      name: p.fullName || p.email,
      detail: `${p.email} · ${p.role}`,
    })),
  );
  const offered = offer((vaults.data ?? []).map((v) => ({ id: v.id, name: v.name })));
  const onlyTeams = who.length > 0 && who.every((id) => teams.some((g) => g.id === id));
  const waiting =
    (!person && (people.isPending || groups.isPending)) || (!vault && vaults.isPending);
  const failed =
    !person && people.isLoadingError
      ? people
      : !person && groups.isLoadingError
        ? groups
        : !vault && vaults.isLoadingError
          ? vaults
          : null;
  const none =
    !waiting &&
    ((!person && persons.length + teams.length === 0) || (!vault && offered.length === 0));

  const submit = async () => {
    const chosenTeams = teams.filter((g) => who.includes(g.id));
    const userIds = person ? [person.id] : persons.flatMap((p) => (who.includes(p.id) ? p.id : []));
    const vaultIds = vault ? [vault.id] : what;
    if (userIds.length + chosenTeams.length === 0) return setError("Choose who to give access to.");
    if (vaultIds.length === 0) return setError("Choose a vault.");
    setError(null);
    try {
      // Either can be asked for again: what someone has already stays.
      const already =
        userIds.length > 0
          ? (await grant.mutateAsync({ userIds, vaultIds, expiresAt: grantExpiry(duration) }))
              .already
          : 0;
      for (const team of chosenTeams) {
        for (const itemId of vaultIds) {
          await add.mutateAsync({ id: team.id, kind: "vaults", itemId });
        }
      }
      const names = [
        ...(userIds.length > 1
          ? [count(userIds.length, "person", "people")]
          : userIds.map((id) => person?.name ?? persons.find((p) => p.id === id)?.name)),
        ...(chosenTeams.length > 1
          ? [count(chosenTeams.length, "group")]
          : chosenTeams.map((g) => g.name)),
      ].join(" and ");
      const opens = vault?.name ?? offered.find((v) => v.id === what[0])?.name;
      toast.success(
        "Access granted",
        `${names} can open ${
          vaultIds.length > 1 ? count(vaultIds.length, "vault") : opens
        }.${already > 0 ? " Access someone had already stays as it was." : ""}`,
      );
      onClose();
    } catch (err) {
      setError(getErrorMessage(err));
    }
  };

  return (
    <Modal
      open
      onOpenChange={(open) => !open && !busy && onClose()}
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
        <p className="text-muted-foreground text-base">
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
              choices={[...teams, ...persons]}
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
          {onlyTeams ? (
            <p className="text-muted-foreground text-sm">{GROUP_KEEPS}</p>
          ) : (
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
              {teams.some((g) => who.includes(g.id)) && (
                <p className="text-muted-foreground mt-1.5 text-sm">
                  This is for the people. {GROUP_KEEPS}
                </p>
              )}
            </div>
          )}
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
              disabled={busy}
            >
              Cancel
            </button>
            <button type="submit" className={buttonStyles.primary} disabled={busy}>
              {busy ? "Granting…" : "Grant access"}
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
              <label className="hover:bg-muted flex cursor-pointer items-center gap-3 px-3 py-2 text-base">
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
                    <span className="text-muted-foreground block truncate text-sm">{c.detail}</span>
                  )}
                </span>
              </label>
            </li>
          );
        })}
        {shown.length === 0 && (
          <li className="text-muted-foreground px-3 py-2 text-sm">Nothing matches.</li>
        )}
      </ul>
    </fieldset>
  );
}
