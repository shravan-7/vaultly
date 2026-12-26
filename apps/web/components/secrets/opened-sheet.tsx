import { Fragment, useEffect, useState, type ReactNode } from "react";
import { ExternalLink, Eye, EyeOff } from "lucide-react";
import { CopyButton } from "@/components/app/copy-button";
import { websiteHref } from "@/lib/secrets/ready-to-use";
import { isOneTimeAddress } from "@/lib/secrets/one-time";
import type { SecretTypeSpec } from "@/lib/secrets/types";
import type { CustomField } from "@/types";
import { CopyCode, OneTimeCode } from "./one-time-code";
import { ValuesPanel, valueName, valueRow } from "./values-panel";

export const ONE_TIME_CODE = "One-time code";

/** A secret's (or version's) values, once opened. */
export interface OpenedValues {
  fields: Record<string, string>;
  customFields: CustomField[];
}

/**
 * OpenedSheet - the decrypted values
 *
 * The one authored motion moment in the product (DESIGN.md): the values
 * fade in while a blue wash crosses them once. With a deadline the first line
 * counts down to when they hide again; the parent owns that timer, and gives
 * the button that hides them sooner. Without one (version history, public
 * shares) there's no first line. `note` is said under the values.
 *
 * A field with nothing in it is left out. Custom fields (Slice 9.2) follow the type's own, under their own names;
 * hidden ones stay masked until shown, one at a time, and copy either way.
 */
export function OpenedSheet({
  spec,
  values,
  customFields = [],
  note,
  sealDeadline,
  headingId,
  action,
}: {
  spec: SecretTypeSpec;
  values: Record<string, string>;
  customFields?: CustomField[] | null | undefined;
  note?: string;
  /** Epoch ms when the parent re-seals the values; omit if it doesn't. */
  sealDeadline?: number;
  /** Names the first line, for the section it heads. */
  headingId?: string;
  /** The button beside it. */
  action?: ReactNode;
}) {
  const remaining = useCountdown(sealDeadline);
  // One polite word when the window is nearly spent — not a chatter of
  // per-second announcements. Screen readers otherwise learn of the
  // re-seal only when the values are already gone. The message is
  // constant ("ten seconds"), so the live region speaks once, on mount;
  // the ticking numeral above stays visual.
  const sealWarning =
    sealDeadline != null && remaining > 0 && remaining <= 10 ? "Values hide in ten seconds" : "";

  const rows = (
    <dl className="reveal-sweep divide-border relative divide-y">
      {spec.fields.map((field) => {
        const value = values[field.name] ?? "";
        if (value === "") return null;
        return (
          <Fragment key={field.name}>
            {field.oneTime && <CodeRow label={ONE_TIME_CODE} value={value} />}
            <OpenedValue
              label={field.label}
              value={value}
              multiline={!!field.multiline}
              hidden={!!field.oneTime}
              link={field.name === "url"}
            />
          </Fragment>
        );
      })}
      {(customFields ?? []).map((field) => (
        <Fragment key={`custom:${field.name}`}>
          {isOneTimeAddress(field.value) && (
            <CodeRow label={`${field.name} code`} value={field.value} />
          )}
          <OpenedValue
            label={field.name}
            value={field.value}
            multiline={field.value.includes("\n")}
            hidden={field.hidden}
          />
        </Fragment>
      ))}
    </dl>
  );

  return (
    <div>
      {sealDeadline == null ? (
        <div className="border-brand bg-card reveal overflow-hidden rounded-2xl border-[1.5px]">
          {rows}
        </div>
      ) : (
        <ValuesPanel
          open
          title={
            <h2 id={headingId} className="text-base tracking-normal">
              Open. {/* Queryable (role=timer) but not live: the warning below speaks once. */}
              <span role="timer" aria-live="off" className="tabular-nums">
                {remaining > 0
                  ? `Hides in ${remaining} ${remaining === 1 ? "second" : "seconds"}.`
                  : "Hiding…"}
              </span>
            </h2>
          }
          action={action}
        >
          {rows}
        </ValuesPanel>
      )}
      {note && <p className="text-muted-foreground mt-2.5 text-sm">{note}</p>}
      {sealWarning && (
        <p role="status" className="sr-only">
          {sealWarning}
        </p>
      )}
    </div>
  );
}

/** Opens a login's website beside this page; nothing for an address that isn't one. */
export function OpenWebsite({ address }: { address: string }) {
  const href = websiteHref(address);
  if (!href) return null;
  return (
    <a
      href={href}
      target="_blank"
      rel="noopener noreferrer"
      aria-label="Open website"
      title="Open website"
      className="text-muted-foreground hover:text-foreground hover:bg-muted flex size-11 items-center justify-center rounded-lg transition-colors lg:size-10"
    >
      <ExternalLink size={17} strokeWidth={1.75} aria-hidden="true" />
    </a>
  );
}

/** The code a one-time key gives now, above the key itself. */
function CodeRow({ label, value }: { label: string; value: string }) {
  return (
    <div className={valueRow}>
      <dt className={valueName}>{label}</dt>
      <dd className="min-w-0 font-mono text-base tabular-nums">
        <OneTimeCode value={value} />
      </dd>
      <dd>
        <CopyCode value={value} what={label} />
      </dd>
    </div>
  );
}

/** Ticks once a second; returns whole seconds left (never below 0). */
function useCountdown(deadline: number | undefined) {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    if (deadline == null) return;
    const id = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(id);
  }, [deadline]);
  return deadline == null ? 0 : Math.max(0, Math.ceil((deadline - now) / 1000));
}

function OpenedValue({
  label,
  value,
  multiline,
  hidden = false,
  link = false,
}: {
  label: string;
  value: string;
  multiline: boolean;
  /** A hidden custom field: masked until shown. */
  hidden?: boolean;
  /** An address to open, if it's one a browser takes. */
  link?: boolean;
}) {
  const [shown, setShown] = useState(!hidden);

  return (
    <div className={valueRow}>
      <dt className={valueName}>{label}</dt>
      <dd
        className={`text-foreground min-w-0 font-mono text-base break-all ${multiline ? "py-2 text-sm! whitespace-pre-wrap" : ""}`}
      >
        {value === "" ? (
          <span className="text-faint">—</span>
        ) : shown ? (
          value
        ) : (
          <span className="text-faint tracking-[0.2em]" aria-label="hidden">
            ••••••••••••
          </span>
        )}
      </dd>
      {value !== "" && (
        <dd className={`flex items-center ${multiline ? "self-start" : ""}`}>
          {hidden && (
            <button
              type="button"
              onClick={() => setShown(!shown)}
              aria-label={shown ? `Hide ${label}` : `Show ${label}`}
              className="text-muted-foreground hover:text-foreground hover:bg-muted flex size-11 items-center justify-center rounded-lg transition-colors lg:size-10"
            >
              {shown ? (
                <EyeOff size={17} strokeWidth={1.75} />
              ) : (
                <Eye size={17} strokeWidth={1.75} />
              )}
            </button>
          )}
          {link && <OpenWebsite address={value} />}
          <CopyButton secret value={value} what={label} />
        </dd>
      )}
    </div>
  );
}
