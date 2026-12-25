"use client";

import { Copy, Download, SquareTerminal, type LucideIcon } from "lucide-react";
import { toast } from "@/components/app/toast";
import { copySecret, forgetCopiedSecret } from "@/lib/clipboard";
import { saveFile } from "@/lib/download";
import { useRevealField } from "@/lib/secrets/hooks";
import { connectionString, fileName, keyFile, sshCommand } from "@/lib/secrets/ready-to-use";
import { mainField, secretTypeSpec } from "@/lib/secrets/types";
import type { OutlineField, SecretType } from "@/types";
import { fieldError } from "./field-error";
import { currentCode } from "./one-time-code";

export interface SecretAction {
  label: string;
  icon: LucideIcon;
  run: () => Promise<void>;
}

/** What identifies a secret to act on: rows, cards and pages all have it. */
export interface ActionTarget {
  id: string;
  vaultId: string;
  type: SecretType;
  label: string;
}

/**
 * What can be done with a secret without showing it. `fields` copies one value
 * each; `ready` gives several put together the way another program takes them.
 * A hidden value is fetched as it's pressed, one field at a time, and the audit
 * log names it.
 */
export function useSecretActions(secret: ActionTarget, outline: OutlineField[] | undefined) {
  const { mutateAsync: revealField } = useRevealField(secret.vaultId, secret.id);
  const spec = secretTypeSpec(secret.type);
  const main = mainField(spec);
  const filled = outline ?? [];
  const plain = Object.fromEntries(
    filled.flatMap((f) => (!f.custom && f.value !== null ? [[f.name, f.value]] : [])),
  );

  const copy = async (what: string, value: string | (() => Promise<string>)) => {
    try {
      if (typeof value === "string") {
        forgetCopiedSecret();
        await navigator.clipboard.writeText(value);
        toast.success(`${what} copied`);
      } else {
        await copySecret(value());
        toast.success(`${what} copied`, "It leaves the clipboard in a minute.");
      }
    } catch (err) {
      toast.error("Couldn't copy", fieldError(err));
    }
  };

  const fields: SecretAction[] = filled.flatMap((f) => {
    const own = f.custom ? undefined : spec.fields.find((s) => s.name === f.name);
    if (!f.custom && (!own || own.multiline)) return [];
    const what = own?.oneTime ? "One-time code" : (own?.label ?? f.name);
    const value =
      f.value ??
      (async () => {
        const text = await revealField(f.name);
        return own?.oneTime ? currentCode(text) : text;
      });
    return [
      {
        label: `Copy ${f.custom ? what : lowerFirst(what)}`,
        icon: Copy,
        run: () => copy(what, value),
      },
    ];
  });

  const ready: SecretAction[] = [];
  // Tried with a stand-in: the password is only fetched once it's wanted.
  if (secret.type === "db_credential" && connectionString(plain, "x")) {
    ready.push({
      label: "Copy connection string",
      icon: Copy,
      run: () =>
        copy(
          "Connection string",
          async () => connectionString(plain, await revealField(main.name)) ?? "",
        ),
    });
  }
  const command = secret.type === "ssh_key" ? sshCommand(plain) : null;
  if (command) {
    ready.push({
      label: "Copy ssh command",
      icon: SquareTerminal,
      run: () => copy("Command", command),
    });
  }
  if (outline && (secret.type === "ssh_key" || secret.type === "env_file")) {
    const isKey = secret.type === "ssh_key";
    ready.push({
      label: isKey ? "Download private key" : "Download file",
      icon: Download,
      run: async () => {
        try {
          const text = await revealField(main.name);
          saveFile(isKey ? keyFile(text) : text, fileName(secret.label, isKey ? "key" : "env"));
        } catch (err) {
          toast.error("Couldn't download it", fieldError(err));
        }
      },
    });
  }
  return { fields, ready };
}

const lowerFirst = (text: string) =>
  /^[A-Z][a-z]/.test(text) ? text.charAt(0).toLowerCase() + text.slice(1) : text;
