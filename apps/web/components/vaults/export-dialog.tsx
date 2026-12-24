"use client";

import { useId, useState } from "react";
import { Download, FileArchive, FileText } from "lucide-react";
import { Modal, buttonStyles, labelStyles, toast } from "@/components/app";
import { getErrorMessage } from "@/lib/api-errors";
import { downloadExport, useRequestExport, useVaultExports } from "@/lib/exports/hooks";
import { formatDateTime } from "@/lib/format";
import type { Vault, VaultExport, VaultExportFormat } from "@/types";
import { RadioOption } from "@/components/app/radio-option";

const FORMATS: {
  value: VaultExportFormat;
  label: string;
  detail: string;
  Icon: typeof FileArchive;
}[] = [
  {
    value: "zip",
    label: "Encrypted ZIP",
    detail: "Every secret, AES-256 encrypted. The password comes in a separate email.",
    Icon: FileArchive,
  },
  {
    value: "env",
    label: ".env file",
    detail:
      "API keys and environment files only, in plain text. Handle it like the secrets it holds.",
    Icon: FileText,
  },
];

/** Bytes as a short size. */
function size(bytes: number | null): string {
  if (bytes == null) return "";
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${Math.round(bytes / 1024)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

/**
 * ExportDialog - export a vault (Slice 6.6)
 *
 * Pick a format; the worker builds the file and emails a link. Your exports
 * of this vault from the last 7 days are listed below, downloadable when
 * ready.
 */
export function ExportDialog({
  vault,
  open,
  onOpenChange,
}: {
  vault: Vault;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const group = useId();
  const [format, setFormat] = useState<VaultExportFormat>("zip");
  const request = useRequestExport(vault.id);
  const exports = useVaultExports(vault.id, open);
  const pending = exports.data?.some((e) => e.status === "pending") ?? false;

  const onSubmit = async (event: React.FormEvent) => {
    event.preventDefault();
    try {
      await request.mutateAsync(format);
      toast.success("Export started", "We'll email you when it's ready.");
    } catch (err) {
      toast.error("Couldn't start the export", getErrorMessage(err));
    }
  };

  return (
    <Modal
      open={open}
      onOpenChange={onOpenChange}
      title={`Export ${vault.name}`}
      description="Prepared in the background. You'll get an email with a link; downloads need you signed in."
      width="lg"
    >
      <form onSubmit={onSubmit} className="space-y-5">
        <fieldset>
          <legend className={labelStyles}>Format</legend>
          <div
            role="radiogroup"
            aria-label="Export format"
            className="mt-2.5 grid gap-2 sm:grid-cols-2"
          >
            {FORMATS.map(({ value, label, detail, Icon }) => {
              const selected = format === value;
              return (
                <RadioOption
                  key={value}
                  name={group}
                  checked={selected}
                  onSelect={() => setFormat(value)}
                  className={`rounded-sm border p-3 text-left transition-colors ${
                    selected ? "border-foreground bg-muted" : "border-border hover:border-border"
                  }`}
                >
                  <span className="text-foreground flex items-center gap-2 text-[14px] font-medium">
                    <Icon size={15} strokeWidth={1.75} aria-hidden="true" />
                    {label}
                  </span>
                  <span className="text-muted-foreground mt-1 block text-[13px] leading-relaxed">
                    {detail}
                  </span>
                </RadioOption>
              );
            })}
          </div>
        </fieldset>
        <div className="flex justify-end">
          <button
            type="submit"
            className={buttonStyles.primary}
            disabled={request.isPending || pending}
          >
            {pending ? "Preparing…" : "Start export"}
          </button>
        </div>
      </form>

      {exports.data && exports.data.length > 0 && (
        <div className="border-border mt-6 border-t pt-5">
          <h3 className={labelStyles}>Your exports (kept 7 days)</h3>
          <ul className="mt-3 space-y-2">
            {exports.data.map((e) => (
              <ExportRow key={e.id} vaultId={vault.id} item={e} />
            ))}
          </ul>
        </div>
      )}
    </Modal>
  );
}

function ExportRow({ vaultId, item }: { vaultId: string; item: VaultExport }) {
  const [busy, setBusy] = useState(false);
  const onDownload = async () => {
    setBusy(true);
    try {
      await downloadExport(vaultId, item.id);
    } catch (err) {
      toast.error("Couldn't download the export", getErrorMessage(err));
    } finally {
      setBusy(false);
    }
  };
  return (
    <li className="border-border flex items-center justify-between gap-3 rounded-sm border px-3 py-2">
      <div className="min-w-0 text-[13px]">
        <p className="text-foreground truncate">
          {item.format === "zip" ? "Encrypted ZIP" : ".env file"}
          {item.status === "ready" && item.secretCount != null && (
            <span className="text-muted-foreground">
              {" "}
              · {item.secretCount} secrets · {size(item.sizeBytes)}
            </span>
          )}
        </p>
        <p className="text-muted-foreground font-mono text-[13px] tabular-nums">
          {formatDateTime(item.createdAt)}
          {item.status === "pending" && " · preparing…"}
          {item.status === "failed" && " · failed"}
          {item.status === "ready" && ` · deleted ${formatDateTime(item.expiresAt)}`}
        </p>
      </div>
      {item.status === "ready" && (
        <button type="button" className={buttonStyles.outline} onClick={onDownload} disabled={busy}>
          <Download size={14} strokeWidth={1.75} aria-hidden="true" />
          Download
        </button>
      )}
    </li>
  );
}
