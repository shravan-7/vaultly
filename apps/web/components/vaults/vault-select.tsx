"use client";

import { useEffect, useEffectEvent } from "react";
import type { UseFormRegisterReturn } from "react-hook-form";
import { fieldErrorStyles, fieldStyles, labelStyles } from "@/components/app";
import { useAllVaults } from "@/lib/vaults/hooks";

/** Which vault something new goes in: those you can open. */
export function VaultSelect({
  id,
  registration,
  choose,
  error,
  disabled = false,
  autoFocus = false,
}: {
  id: string;
  registration: UseFormRegisterReturn;
  /** Sets the form's value: with one vault there's nothing to ask. */
  choose: (vaultId: string) => void;
  error?: string | undefined;
  disabled?: boolean;
  autoFocus?: boolean;
}) {
  const vaults = (useAllVaults().data ?? []).filter((v) => v.access !== "none");
  const only = vaults.length === 1 ? vaults[0]?.id : undefined;
  const chooseOnly = useEffectEvent(choose);
  useEffect(() => {
    if (only) chooseOnly(only);
  }, [only]);
  return (
    <div>
      <label htmlFor={id} className={labelStyles}>
        Vault
      </label>
      <select
        // A choice made before its options came is lost; start over with them.
        key={vaults.length === 0 ? "loading" : "ready"}
        id={id}
        disabled={disabled}
        autoFocus={autoFocus}
        aria-invalid={error ? true : undefined}
        aria-describedby={error ? `${id}-error` : `${id}-hint`}
        className={`${fieldStyles} mt-2`}
        {...registration}
      >
        <option value="">Choose a vault</option>
        {vaults.map((v) => (
          <option key={v.id} value={v.id}>
            {v.name}
          </option>
        ))}
      </select>
      {error ? (
        <p id={`${id}-error`} role="alert" className={fieldErrorStyles}>
          {error}
        </p>
      ) : (
        <p id={`${id}-hint`} className="text-muted-foreground mt-1.5 text-sm">
          Everyone who can open the vault can open the secret.
        </p>
      )}
    </div>
  );
}
