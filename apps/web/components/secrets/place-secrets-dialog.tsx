"use client";

import { useState } from "react";
import {
  Modal,
  buttonStyles,
  fieldErrorStyles,
  fieldStyles,
  labelStyles,
  toast,
} from "@/components/app";
import { getErrorMessage } from "@/lib/api-errors";
import { PartlyDone } from "@/lib/secrets/by-vault";
import { useBulkSecrets } from "@/lib/secrets/hooks";
import { useAllVaults } from "@/lib/vaults/hooks";
import { useCan } from "@/lib/workspace/permissions";
import type { Secret } from "@/types";

type Way = "move" | "copy";

/**
 * PlaceSecretsDialog - move secrets to another vault, or copy them (ADR-088)
 *
 * Moving takes them out of this vault, so it's for those who may delete here;
 * anyone who can edit may copy. It says who gains and loses access, since
 * that's what a vault decides.
 */
export function PlaceSecretsDialog({
  vault,
  secrets,
  open,
  onOpenChange,
  onDone,
  onPartlyDone,
}: {
  /** The one vault they're in; absent when they're from several. */
  vault?: { id: string; name: string } | undefined;
  secrets: Pick<Secret, "id" | "label" | "vaultId">[];
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** What was done, where to, and the secrets there now (new ones for a copy). */
  onDone?: (way: Way, toVaultId: string, secretIds: string[]) => void;
  /** Some were done and the rest failed: the ones that were. */
  onPartlyDone?: (secretIds: string[]) => void;
}) {
  const canMove = useCan()("trash_secrets");
  const [way, setWay] = useState<Way>(canMove ? "move" : "copy");
  const [to, setTo] = useState("");
  const [error, setError] = useState<string | null>(null);
  const { data: vaults, isPending, isError } = useAllVaults();
  const bulk = useBulkSecrets();

  // A copy may stay in this vault; a move can't. Of several vaults' secrets,
  // those there already stay.
  const choices = (vaults ?? []).filter(
    (v) => v.access !== "none" && (way === "copy" || v.id !== vault?.id),
  );
  const target = choices.find((v) => v.id === to);
  const what = secrets.length === 1 ? `“${secrets[0]?.label}”` : `${secrets.length} secrets`;

  const submit = async () => {
    setError(null);
    if (!target) {
      setError("Choose a vault.");
      return;
    }
    const going = way === "move" ? secrets.filter((s) => s.vaultId !== target.id) : secrets;
    if (going.length === 0) {
      setError(`They're in ${target.name} already.`);
      return;
    }
    try {
      const ids = await bulk.mutateAsync({
        action: way,
        secrets: going,
        toVaultId: target.id,
      });
      toast.success(
        way === "move" ? `Moved to ${target.name}` : `Copied to ${target.name}`,
        going.length === 1 ? going[0]?.label : `${going.length} secrets`,
      );
      onOpenChange(false);
      onDone?.(way, target.id, ids);
    } catch (err) {
      if (err instanceof PartlyDone) onPartlyDone?.(err.done);
      setError(getErrorMessage(err));
    }
  };

  return (
    <Modal
      open={open}
      onOpenChange={(next) => !bulk.isPending && onOpenChange(next)}
      title={canMove ? "Move or copy" : "Copy"}
      description={
        canMove
          ? `${what}, from ${vault?.name ?? "the vaults they’re in"}.`
          : `${what}, to another vault.`
      }
    >
      <form
        className="space-y-5"
        onSubmit={(event) => {
          event.preventDefault();
          void submit();
        }}
      >
        {canMove && (
          <fieldset>
            <legend className={labelStyles}>What to do</legend>
            <div className="mt-2 flex gap-5 text-base">
              {(["move", "copy"] as const).map((w) => (
                <label key={w} className="flex items-center gap-2">
                  <input
                    type="radio"
                    name="place-way"
                    checked={way === w}
                    onChange={() => setWay(w)}
                  />
                  {w === "move" ? "Move" : "Copy"}
                </label>
              ))}
            </div>
          </fieldset>
        )}
        <div>
          <label htmlFor="place-vault" className={labelStyles}>
            To vault
          </label>
          <select
            id="place-vault"
            value={target ? to : ""}
            onChange={(event) => setTo(event.target.value)}
            disabled={isPending}
            className={`${fieldStyles} mt-2`}
          >
            <option value="">{isPending ? "Loading vaults…" : "Choose a vault"}</option>
            {choices.map((v) => (
              <option key={v.id} value={v.id}>
                {v.id === vault?.id ? `${v.name} (this vault)` : v.name}
              </option>
            ))}
          </select>
          {!isPending && !isError && choices.length === 0 && (
            <p className="text-muted-foreground mt-2 text-sm">
              There&apos;s no other vault you can open.
            </p>
          )}
          {isError && (
            <p role="alert" className={fieldErrorStyles}>
              Couldn&apos;t load your vaults. Close this and try again.
            </p>
          )}
        </div>
        <p className="text-muted-foreground text-sm">
          {way === "move"
            ? "Whoever can open that vault will have access, and whoever can only open the one it’s in will lose it. The history goes along. Share links stop working."
            : "Whoever can open that vault will have access to the copy. It has the current values, tags and expiry, and a history of its own."}
        </p>
        {error && (
          <p role="alert" className={fieldErrorStyles}>
            {error}
          </p>
        )}
        <div className="flex justify-end gap-3">
          <button
            type="button"
            className={buttonStyles.ghost}
            disabled={bulk.isPending}
            onClick={() => onOpenChange(false)}
          >
            Cancel
          </button>
          <button type="submit" className={buttonStyles.primary} disabled={bulk.isPending}>
            {way === "move" ? "Move" : "Copy"}
          </button>
        </div>
      </form>
    </Modal>
  );
}
