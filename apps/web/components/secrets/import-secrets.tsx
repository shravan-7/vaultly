"use client";

import { useEffect, useEffectEvent, useId, useMemo, useRef, useState, type ReactNode } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { ArrowLeft, FileUp } from "lucide-react";
import {
  PageHeader,
  buttonStyles,
  fieldErrorStyles,
  fieldStyles,
  labelStyles,
  toast,
  legendStyles,
} from "@/components/app";
import { RequirePermission } from "@/components/app/require-permission";
import { VaultLoader } from "@/components/vaults/vault-loader";
import { getErrorMessage } from "@/lib/api-errors";
import { useImportSecrets, usePreviewImport } from "@/lib/secrets/hooks";
import { SECRET_TYPES, secretTypeSpec } from "@/lib/secrets/types";
import {
  IMPORT_MAX_BYTES,
  type ImportFormat,
  type ImportMapping,
  type ImportPlan,
  type ImportRequest,
  type SecretType,
  type Vault,
} from "@/types";
import { Loading } from "@/components/app/loading";
import { RadioOption } from "@/components/app/radio-option";

interface FormatSpec {
  value: ImportFormat;
  label: string;
  accept: string;
  hint: ReactNode;
}

const ENV_FORMAT: FormatSpec = {
  value: "env",
  label: ".env",
  accept: ".env,text/plain",
  hint: (
    <>
      NAME=value lines, as <code>vaultly env</code> writes them.
    </>
  ),
};

const FORMATS: FormatSpec[] = [
  ENV_FORMAT,
  {
    value: "bitwarden",
    label: "Bitwarden",
    accept: ".json,application/json",
    hint: "File → Export vault → .json (not encrypted).",
  },
  {
    value: "1password",
    label: "1Password",
    accept: ".csv,text/csv",
    hint: "File → Export → CSV.",
  },
  {
    value: "csv",
    label: "Other CSV",
    accept: ".csv,text/csv",
    hint: "A header row; you pick which column is what.",
  },
];

const NO_COLUMN = "";

/** Import page body (Slice 9.1), for roles that may create secrets. */
export function ImportSecrets({ vaultId }: { vaultId: string }) {
  return (
    <RequirePermission
      permission="edit_secrets"
      what="Importing secrets"
      who="members, admins and the owner"
    >
      <VaultLoader vaultId={vaultId}>{(vault) => <ImportForm vault={vault} />}</VaultLoader>
    </RequirePermission>
  );
}

/**
 * ImportForm - pick a format and a file, check the preview, import
 *
 * The file is read in the browser and sent as text; the API reads it in
 * memory and keeps nothing, so confirming sends it again. The preview
 * names what would be created and what can't be, never a value.
 */
function ImportForm({ vault }: { vault: Vault }) {
  const group = useId();
  const router = useRouter();
  const preview = usePreviewImport(vault.id);
  const run = useImportSecrets(vault.id);
  const [format, setFormat] = useState<ImportFormat>("env");
  const [fileName, setFileName] = useState("");
  const [content, setContent] = useState<string | null>(null);
  const [fileError, setFileError] = useState<string | null>(null);
  const [envMode, setEnvMode] = useState<"file" | "variables">("file");
  const [label, setLabel] = useState("");
  const [mapping, setMapping] = useState<ImportMapping | null>(null);
  const [plan, setPlan] = useState<ImportPlan | null>(null);
  const [planError, setPlanError] = useState<string | null>(null);
  // A CSV's columns, kept apart from the plan so the mapping stays on
  // screen while a preview fails.
  const [headers, setHeaders] = useState<string[] | null>(null);
  const asked = useRef(0);
  const spec = FORMATS.find((f) => f.value === format) ?? ENV_FORMAT;

  const req = useMemo<ImportRequest | null>(
    () =>
      content === null
        ? null
        : {
            format,
            content,
            ...(format === "env" ? { envMode, label } : {}),
            ...(format === "csv" ? { mapping } : {}),
          },
    [content, format, envMode, label, mapping],
  );

  // Preview again whenever the file or a choice changes; only the latest
  // answer counts.
  const { mutateAsync } = preview;
  useEffect(() => {
    if (!req) return;
    const n = ++asked.current;
    mutateAsync(req)
      .then((p) => {
        if (n !== asked.current) return;
        setPlan(p);
        setPlanError(null);
        if (p.headers) setHeaders(p.headers);
      })
      .catch((err: unknown) => {
        if (n !== asked.current) return;
        setPlan(null);
        setPlanError(getErrorMessage(err));
      });
  }, [mutateAsync, req]);

  const pickFormat = (next: ImportFormat) => {
    asked.current++; // a preview still on its way is for the old choice
    setFormat(next);
    setContent(null);
    setFileName("");
    setMapping(null);
    setHeaders(null);
    setPlan(null);
    setPlanError(null);
  };

  const pickFile = async (file: File | undefined) => {
    asked.current++;
    setFileError(null);
    setPlan(null);
    setPlanError(null);
    setMapping(null);
    setHeaders(null);
    if (!file) {
      setContent(null);
      return;
    }
    if (file.size > IMPORT_MAX_BYTES) {
      setContent(null);
      setFileError("The file is over 4 MiB. Split it and import the parts.");
      return;
    }
    setFileName(file.name);
    if (format === "env" && !label) setLabel(file.name.slice(0, 128));
    setContent(await file.text());
  };

  // A file dropped anywhere on the page counts, so none opens in its place.
  const input = useRef<HTMLInputElement>(null);
  const [dragging, setDragging] = useState(false);
  const onDrag = useEffectEvent((event: DragEvent) => {
    if (!event.dataTransfer?.types.includes("Files")) return;
    event.preventDefault();
    if (event.type === "dragover") setDragging(true);
    else if (event.type === "drop") {
      setDragging(false);
      const files = event.dataTransfer.files;
      if (files.length !== 1) {
        setFileError("Drop one file at a time.");
        return;
      }
      if (input.current) input.current.files = files;
      void pickFile(files[0]);
    } else if (!event.relatedTarget) setDragging(false); // left the window
  });
  useEffect(() => {
    const listen = (event: DragEvent) => onDrag(event);
    const kinds = ["dragover", "dragleave", "drop"] as const;
    for (const kind of kinds) window.addEventListener(kind, listen);
    return () => {
      for (const kind of kinds) window.removeEventListener(kind, listen);
    };
  }, []);

  const onImport = async () => {
    if (!req) return;
    try {
      const done = await run.mutateAsync(req);
      const n = done.created ?? 0;
      toast.success(
        `Imported ${n} secret${n === 1 ? "" : "s"}`,
        done.problems.length > 0
          ? `${done.problems.length} skipped, as the preview showed.`
          : `Encrypted in ${vault.name}.`,
      );
      router.push(`/vaults/${vault.id}`);
    } catch (err) {
      toast.error("Couldn't import", getErrorMessage(err));
    }
  };

  const needsMapping = format === "csv" && !mapping;
  const count = plan?.planned.length ?? 0;

  return (
    <div className="mx-auto max-w-3xl">
      <Link
        href={`/vaults/${vault.id}`}
        className="text-muted-foreground hover:text-foreground mb-6 inline-flex items-center gap-1.5 text-[13px] transition-colors"
      >
        <ArrowLeft size={14} strokeWidth={1.75} aria-hidden="true" />
        {vault.name}
      </Link>
      <PageHeader
        title="Import secrets"
        description={`Bring secrets into ${vault.name} from a file. Nothing is saved until you confirm, and the file itself is never stored.`}
      />

      <div className="mt-8 space-y-8">
        <fieldset className="border-border bg-card space-y-5 rounded-xl border p-5">
          <legend className={legendStyles}>File</legend>
          <div className="grid gap-2 sm:grid-cols-4" role="radiogroup" aria-label="Format">
            {FORMATS.map((f) => (
              <RadioOption
                key={f.value}
                name={group}
                checked={format === f.value}
                onSelect={() => pickFormat(f.value)}
                className={`rounded-lg border px-3 py-2.5 text-left text-[13px] transition-colors ${
                  format === f.value
                    ? "border-sage text-foreground bg-muted"
                    : "border-border text-muted-foreground hover:text-foreground"
                }`}
              >
                {f.label}
              </RadioOption>
            ))}
          </div>
          <div
            className={`rounded-lg border border-dashed p-4 transition-colors ${dragging ? "border-sage bg-sage-wash" : "border-border"}`}
          >
            <label htmlFor="import-file" className={labelStyles}>
              {spec.label} file
            </label>
            <input
              key={format}
              ref={input}
              id="import-file"
              type="file"
              accept={spec.accept}
              onChange={(event) => void pickFile(event.target.files?.[0])}
              className="text-muted-foreground file:border-border file:text-foreground hover:file:bg-muted mt-2 block w-full text-[13px] file:mr-3 file:rounded-lg file:border file:bg-transparent file:px-3 file:py-2"
            />
            {fileError ? (
              <p role="alert" className={fieldErrorStyles}>
                {fileError}
              </p>
            ) : (
              <p className="text-muted-foreground mt-2 text-[13px]">
                {dragging ? (
                  "Drop it to see what it holds."
                ) : (
                  <>Or drop it on this page. {spec.hint}</>
                )}
              </p>
            )}
          </div>

          {format === "env" && (
            <div className="grid gap-5 sm:grid-cols-2">
              <fieldset>
                <legend className={labelStyles}>Import as</legend>
                <div className="mt-2 space-y-2">
                  {(
                    [
                      [
                        "file",
                        "One environment file",
                        <>
                          Kept whole, as <code>vaultly env</code> reads it.
                        </>,
                      ],
                      ["variables", "A secret per variable", "Each an API key named after it."],
                    ] as const
                  ).map(([value, title, detail]) => (
                    <label key={value} className="flex items-start gap-2.5 text-[13px]">
                      <input
                        type="radio"
                        name="env-mode"
                        checked={envMode === value}
                        onChange={() => setEnvMode(value)}
                        className="accent-foreground mt-0.5 size-4"
                      />
                      <span>
                        <span className="text-foreground block">{title}</span>
                        <span className="text-faint block text-[13px]">{detail}</span>
                      </span>
                    </label>
                  ))}
                </div>
              </fieldset>
              {envMode === "file" && (
                <div>
                  <label htmlFor="import-label" className={labelStyles}>
                    Label
                  </label>
                  <input
                    id="import-label"
                    value={label}
                    maxLength={128}
                    onChange={(event) => setLabel(event.target.value)}
                    placeholder="Imported .env"
                    className={`${fieldStyles} mt-2`}
                  />
                </div>
              )}
            </div>
          )}
        </fieldset>

        {format === "csv" && headers && (
          <ColumnMapping headers={headers} mapping={mapping} onChange={setMapping} />
        )}

        {content !== null && (
          <section aria-labelledby="preview-heading" className="space-y-4">
            <h2 id="preview-heading" className={labelStyles}>
              Preview{" "}
              {fileName && <span className="tracking-normal normal-case">· {fileName}</span>}
            </h2>
            {planError ? (
              <p role="alert" className="text-error font-mono text-[13px]">
                {planError}
              </p>
            ) : !plan ? (
              <Loading className="border-border bg-card h-24 rounded-xl border" />
            ) : needsMapping ? (
              <p className="text-muted-foreground text-[13px]">
                Pick a type and the label column above to see what would be imported.
              </p>
            ) : (
              <PlanView plan={plan} />
            )}
          </section>
        )}

        <div className="flex justify-end gap-3">
          <Link href={`/vaults/${vault.id}`} className={buttonStyles.outline}>
            Cancel
          </Link>
          <button
            type="button"
            className={buttonStyles.primary}
            disabled={!plan || needsMapping || count === 0 || run.isPending || preview.isPending}
            onClick={() => void onImport()}
          >
            <FileUp size={14} strokeWidth={1.75} aria-hidden="true" />
            {run.isPending
              ? "Importing…"
              : count === 0
                ? "Import"
                : `Import ${count} secret${count === 1 ? "" : "s"}`}
          </button>
        </div>
      </div>
    </div>
  );
}

function PlanView({ plan }: { plan: ImportPlan }) {
  return (
    <>
      {plan.planned.length === 0 ? (
        <p className="text-muted-foreground text-[13px]">Nothing in this file can be imported.</p>
      ) : (
        <table
          className="w-full border-collapse text-left text-[13px]"
          aria-label="Secrets to import"
        >
          <thead>
            <tr className="microcap">
              <th className="py-2 pr-3 font-normal">Row</th>
              <th className="py-2 pr-3 font-normal">Label</th>
              <th className="py-2 pr-3 font-normal">Type</th>
              <th className="py-2 font-normal">Fields</th>
            </tr>
          </thead>
          <tbody className="divide-border-subtle divide-y">
            {plan.planned.map((p) => {
              const spec = secretTypeSpec(p.type);
              const names = [
                ...p.fields.map((f) => spec.fields.find((s) => s.name === f)?.label ?? f),
                ...p.customFields,
              ];
              return (
                <tr key={p.row}>
                  <td className="text-faint py-2 pr-3 align-top font-mono tabular-nums">{p.row}</td>
                  <td className="text-foreground py-2 pr-3 align-top break-words">{p.label}</td>
                  <td className="py-2 pr-3 align-top">{spec.label}</td>
                  <td className="text-muted-foreground py-2 align-top break-words">
                    {names.join(", ") || "—"}
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      )}
      {plan.problems.length > 0 && (
        <div className="border-border bg-card rounded-xl border p-4">
          <h3 className="text-foreground text-[13px] font-medium">
            {plan.problems.length} won&apos;t be imported
          </h3>
          <ul aria-label="Rows that won't be imported" className="mt-2 space-y-1.5 text-[13px]">
            {plan.problems.map((p) => (
              <li key={`${p.row}:${p.label}`} className="flex gap-3">
                <span className="text-faint w-10 shrink-0 font-mono tabular-nums">{p.row}</span>
                <span className="text-muted-foreground min-w-0 break-words">
                  {p.label && <span className="text-foreground">{p.label}: </span>}
                  {p.reason}
                </span>
              </li>
            ))}
          </ul>
        </div>
      )}
    </>
  );
}

/** Which column is what, for a CSV of any shape. */
function ColumnMapping({
  headers,
  mapping,
  onChange,
}: {
  headers: string[];
  mapping: ImportMapping | null;
  onChange: (next: ImportMapping | null) => void;
}) {
  const [type, setType] = useState<SecretType | "">(mapping?.type ?? "");
  const [labelCol, setLabelCol] = useState(mapping?.label ?? NO_COLUMN);
  const [fields, setFields] = useState<Record<string, string>>(mapping?.fields ?? {});
  const [tags, setTags] = useState(mapping?.tags ?? NO_COLUMN);
  const [rest, setRest] = useState(mapping?.rest ?? false);

  // A usable mapping goes up as soon as there's a type and a label.
  useEffect(() => {
    onChange(
      type && labelCol
        ? {
            type,
            label: labelCol,
            fields: Object.fromEntries(
              Object.entries(fields).filter(([, col]) => col !== NO_COLUMN),
            ),
            description: "",
            tags,
            rest,
          }
        : null,
    );
  }, [type, labelCol, fields, tags, rest, onChange]);

  const columnSelect = (id: string, value: string, set: (v: string) => void, none = "—") => (
    <select
      id={id}
      value={value}
      onChange={(event) => set(event.target.value)}
      className={`${fieldStyles} mt-2`}
    >
      <option value={NO_COLUMN}>{none}</option>
      {headers.map((h, i) => {
        // Columns are mapped by name, ignoring case as the API does: one
        // without a name, or with an earlier one's, can't be told apart.
        const unusable =
          h.trim() === "" ||
          headers.findIndex((other) => other.toLowerCase() === h.toLowerCase()) !== i;
        return (
          <option key={`${i}:${h}`} value={unusable ? `#${i}` : h} disabled={unusable}>
            {h.trim() === ""
              ? `Column ${i + 1} (no name)`
              : unusable
                ? `${h} (column ${i + 1}, a repeated name)`
                : h}
          </option>
        );
      })}
    </select>
  );

  return (
    <fieldset className="border-border bg-card space-y-5 rounded-xl border p-5">
      <legend className={legendStyles}>Columns</legend>
      <div className="grid gap-5 sm:grid-cols-2">
        <div>
          <label htmlFor="map-type" className={labelStyles}>
            Secret type
          </label>
          <select
            id="map-type"
            value={type}
            onChange={(event) => {
              setType(event.target.value as SecretType | "");
              setFields({});
            }}
            className={`${fieldStyles} mt-2`}
          >
            <option value="">Pick a type</option>
            {SECRET_TYPES.map((t) => (
              <option key={t.type} value={t.type}>
                {t.label}
              </option>
            ))}
          </select>
        </div>
        <div>
          <label htmlFor="map-label" className={labelStyles}>
            Label column
          </label>
          {columnSelect("map-label", labelCol, setLabelCol, "Pick a column")}
        </div>
        {type &&
          secretTypeSpec(type).fields.map((f) => (
            <div key={f.name}>
              <label htmlFor={`map-${f.name}`} className={labelStyles}>
                {f.label}
              </label>
              {columnSelect(`map-${f.name}`, fields[f.name] ?? NO_COLUMN, (v) =>
                setFields({ ...fields, [f.name]: v }),
              )}
            </div>
          ))}
        <div>
          <label htmlFor="map-tags" className={labelStyles}>
            Tags column
          </label>
          {columnSelect("map-tags", tags, setTags)}
        </div>
      </div>
      <label className="text-muted-foreground flex items-center gap-2 text-[13px]">
        <input
          type="checkbox"
          checked={rest}
          onChange={() => setRest(!rest)}
          className="accent-foreground size-4"
        />
        Keep every other column as a custom field
      </label>
    </fieldset>
  );
}
