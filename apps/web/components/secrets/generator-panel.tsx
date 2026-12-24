"use client";

import { useCallback, useEffect, useState } from "react";
import { RefreshCw } from "lucide-react";
import { buttonStyles, fieldStyles, labelStyles, toast } from "@/components/app";
import {
  CHARACTER_SETS,
  DEFAULT_CHARACTERS,
  DEFAULT_PASSPHRASE,
  MAX_LENGTH,
  MAX_WORDS,
  MIN_LENGTH,
  MIN_WORDS,
  SEPARATORS,
  entropyBits,
  generateCharacters,
  generatePassphrase,
  loadWordlist,
  type CharacterOptions,
  type CharacterSet,
  type GeneratorOptions,
  type PassphraseOptions,
} from "@/lib/secrets/generate";
import { RadioOption } from "@/components/app/radio-option";

const SET_LABELS: Record<CharacterSet, string> = {
  uppercase: "A–Z",
  lowercase: "a–z",
  digits: "2–9",
  symbols: "!@#…",
};

const SEPARATOR_LABELS: Record<PassphraseOptions["separator"], string> = {
  "-": "Hyphen  -",
  " ": "Space",
  ".": "Period  .",
  _: "Underscore  _",
};

/**
 * GeneratorPanel - how a generated value is made (Slice 9.2)
 *
 * Opens under a field once the wand has filled it. Every change makes a
 * new value straight into the field, so the panel is only ever about the
 * recipe: characters from chosen sets, or a passphrase from the EFF list.
 * Strength is shown in bits, from the recipe, never from the value.
 */
export function GeneratorPanel({
  id,
  fieldLabel,
  onValue,
  onClose,
}: {
  id: string;
  fieldLabel: string;
  onValue: (value: string) => void;
  onClose: () => void;
}) {
  const [characters, setCharacters] = useState<CharacterOptions>(DEFAULT_CHARACTERS);
  const [passphrase, setPassphrase] = useState<PassphraseOptions>(DEFAULT_PASSPHRASE);
  const [kind, setKind] = useState<GeneratorOptions["kind"]>("characters");
  const options: GeneratorOptions = kind === "characters" ? characters : passphrase;

  const make = useCallback(
    async (next: GeneratorOptions) => {
      try {
        onValue(
          next.kind === "characters"
            ? generateCharacters(next)
            : generatePassphrase(next, await loadWordlist()),
        );
      } catch {
        toast.error("Couldn't generate a value", "Reload the page and try again.");
      }
    },
    [onValue],
  );

  // Close on Escape, like the app's other popovers.
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => event.key === "Escape" && onClose();
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);

  const pick = (next: GeneratorOptions) => {
    if (next.kind === "characters") setCharacters(next);
    else setPassphrase(next);
    setKind(next.kind);
    void make(next);
  };

  return (
    <div
      id={id}
      role="group"
      aria-label={`Generate ${fieldLabel.toLowerCase()}`}
      className="border-border bg-panel mt-2 space-y-4 rounded-lg border p-4"
    >
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div
          className="border-border inline-flex rounded-lg border p-0.5"
          role="radiogroup"
          aria-label="Kind"
        >
          {(["characters", "passphrase"] as const).map((k) => (
            <RadioOption
              key={k}
              name={`${id}-kind`}
              checked={kind === k}
              onSelect={() => pick(k === "characters" ? characters : passphrase)}
              className={`rounded-md px-3 py-1.5 text-[13px] transition-colors ${
                kind === k
                  ? "bg-muted text-foreground"
                  : "text-muted-foreground hover:text-foreground"
              }`}
            >
              {k === "characters" ? "Characters" : "Passphrase"}
            </RadioOption>
          ))}
        </div>
        <span className="text-faint font-mono text-[13px] tabular-nums" aria-live="polite">
          ≈ {entropyBits(options)} bits
        </span>
      </div>

      {kind === "characters" ? (
        <>
          <Slider
            id={`${id}-length`}
            label="Length"
            value={characters.length}
            min={MIN_LENGTH}
            max={MAX_LENGTH}
            onChange={(length) => pick({ ...characters, length })}
          />
          <fieldset>
            <legend className={labelStyles}>Characters</legend>
            <div className="mt-2 flex flex-wrap gap-x-5 gap-y-2">
              {(Object.keys(CHARACTER_SETS) as CharacterSet[]).map((set) => {
                const on = characters.sets.includes(set);
                const last = on && characters.sets.length === 1;
                return (
                  <label
                    key={set}
                    className="text-muted-foreground flex items-center gap-2 text-[13px]"
                  >
                    <input
                      type="checkbox"
                      checked={on}
                      disabled={last}
                      title={last ? "Keep at least one set" : undefined}
                      onChange={() =>
                        pick({
                          ...characters,
                          sets: on
                            ? characters.sets.filter((s) => s !== set)
                            : [...characters.sets, set],
                        })
                      }
                      className="accent-foreground size-4"
                    />
                    <span className="font-mono tabular-nums">{SET_LABELS[set]}</span>
                  </label>
                );
              })}
            </div>
          </fieldset>
        </>
      ) : (
        <>
          <Slider
            id={`${id}-words`}
            label="Words"
            value={passphrase.words}
            min={MIN_WORDS}
            max={MAX_WORDS}
            onChange={(words) => pick({ ...passphrase, words })}
          />
          <div className="flex flex-wrap items-end gap-5">
            <div>
              <label htmlFor={`${id}-separator`} className={labelStyles}>
                Between words
              </label>
              <select
                id={`${id}-separator`}
                value={passphrase.separator}
                onChange={(event) =>
                  pick({
                    ...passphrase,
                    separator: event.target.value as PassphraseOptions["separator"],
                  })
                }
                className={`${fieldStyles} mt-2 w-auto!`}
              >
                {SEPARATORS.map((s) => (
                  <option key={s} value={s}>
                    {SEPARATOR_LABELS[s]}
                  </option>
                ))}
              </select>
            </div>
            <label className="text-muted-foreground flex items-center gap-2 pb-2.5 text-[13px]">
              <input
                type="checkbox"
                checked={passphrase.capitalize}
                onChange={() => pick({ ...passphrase, capitalize: !passphrase.capitalize })}
                className="accent-foreground size-4"
              />
              Capitalize words
            </label>
          </div>
          <p className="text-faint text-[13px]">
            Words from the{" "}
            <a
              href="https://www.eff.org/dice"
              target="_blank"
              rel="noreferrer"
              className="hover:text-foreground underline underline-offset-2"
            >
              EFF&apos;s long wordlist
            </a>{" "}
            (CC BY 3.0).
          </p>
        </>
      )}

      <div className="flex justify-end gap-2">
        <button type="button" className={buttonStyles.ghost} onClick={() => void make(options)}>
          <RefreshCw size={14} strokeWidth={1.75} aria-hidden="true" />
          Another
        </button>
        <button type="button" className={buttonStyles.outline} onClick={onClose}>
          Done
        </button>
      </div>
    </div>
  );
}

function Slider({
  id,
  label,
  value,
  min,
  max,
  onChange,
}: {
  id: string;
  label: string;
  value: number;
  min: number;
  max: number;
  onChange: (value: number) => void;
}) {
  return (
    <div>
      <label htmlFor={id} className={labelStyles}>
        {label}
      </label>
      <div className="mt-2 flex items-center gap-3">
        <input
          id={id}
          type="range"
          min={min}
          max={max}
          value={value}
          onChange={(event) => onChange(Number(event.target.value))}
          className="accent-foreground flex-1"
        />
        <span
          className="text-foreground w-8 text-right font-mono text-[13px] tabular-nums"
          aria-hidden="true"
        >
          {value}
        </span>
      </div>
    </div>
  );
}
