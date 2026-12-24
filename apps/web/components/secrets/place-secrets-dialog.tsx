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
import { useBulkSecrets } from "@/lib/secrets/hooks";
import { useAllVaults } from "@/lib/vaults/hooks";
import { useCan } from "@/lib/workspace/permissions";
import type { Secret, Vault } from "@/types";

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
}: {
  vault: Vault;
  secrets: Pick<Secret, "id" | "label">[];
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** What was done, where to, and the secrets there now (new ones for a copy). */
  onDone?: (way: Way, toVaultId: string, secretIds: string[]) => void;
}) {
  const canMove = useCan()("trash_secrets");
  const [way, setWay] = useState<Way>(canMove ? "move" : "copy");
  const [to, setTo] = useState("");
  const [error, setError] = useState<string | null>(null);
  const { data: vaults, isPending, isError } = useAllVaults();
  const bulk = useBulkSecrets(vault.id);

  // A copy may stay in this vault; a move can't.
  const choices = (vaults ?? []).filter(
    (v) => v.access !== "none" && (way === "copy" || v.id !== vault.id),
  );
  const target = choices.find((v) => v.id === to);
  const what = secrets.length === 1 ? `“${secrets[0]?.label}”` : `${secrets.length} secrets`;

  const submit = async () => {
    setError(null);
    if (!target) {
      setError("Choose a vault.");
      return;
    }
    try {
      const ids = await bulk.mutateAsync({
        action: way,
        secretIds: secrets.map((s) => s.id),
        toVaultId: target.id,
      });
      toast.success(
        way === "move" ? `Moved to ${target.name}` : `Copied to ${target.name}`,
        secrets.length === 1 ? secrets[0]?.label : `${secrets.length} secrets`,
      );
      onOpenChange(false);
      onDone?.(way, target.id, ids);
    } catch (err) {
      setError(getErrorMessage(err));
    }
  };

  return (
    <Modal
      open={open}
      onOpenChange={(next) => !bulk.isPending && onOpenChange(next)}
      title={canMove ? "Move or copy" : "Copy"}
      description={canMove ? `${what}, from ${vault.name}.` : `${what}, to another vault.`}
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
            <div className="mt-2 flex gap-5 text-[14px]">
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
                {v.id === vault.id ? `${v.name} (this vault)` : v.name}
              </option>
            ))}
          </select>
          {!isPending && !isError && choices.length === 0 && (
            <p className="text-muted-foreground mt-2 text-[13px]">
              There&apos;s no other vault you can open.
            </p>
          )}
          {isError && (
            <p role="alert" className={fieldErrorStyles}>
              Couldn&apos;t load your vaults. Close this and try again.
            </p>
          )}
        </div>
        <p className="text-muted-foreground text-[13.5px]">
          {way === "move"
            ? "Whoever can open that vault will have access, and whoever can only open this one will lose it. The history goes along. Share links stop working."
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
